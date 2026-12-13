package lookup

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/ph/cetautomatix/services/mimir/internal/barcode"
	"github.com/ph/cetautomatix/services/mimir/internal/catalog"
	"github.com/ph/cetautomatix/services/mimir/internal/googlebooks"
)

var testNow = time.Date(2026, 12, 13, 15, 4, 5, 0, time.UTC)

// fakeCatalog is an in-memory catalog with the same counting rules as catalog.Store.
type fakeCatalog struct {
	mu     sync.Mutex
	books  map[string]catalog.Book
	err    error // returned by every call when set
	writes int
}

func newFakeCatalog() *fakeCatalog { return &fakeCatalog{books: map[string]catalog.Book{}} }

func (f *fakeCatalog) Increment(_ context.Context, isbn13 string, now time.Time) (catalog.Book, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return catalog.Book{}, false, f.err
	}
	b, ok := f.books[isbn13]
	if !ok {
		return catalog.Book{}, false, nil
	}
	f.writes++
	b.LookupCount++
	b.LastLookedUp = now
	f.books[isbn13] = b
	return b, true, nil
}

func (f *fakeCatalog) InsertOrIncrement(_ context.Context, b catalog.Book, now time.Time) (catalog.Book, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return catalog.Book{}, f.err
	}
	f.writes++
	if old, ok := f.books[b.ISBN13]; ok {
		old.LookupCount++
		old.LastLookedUp = now
		f.books[b.ISBN13] = old
		return old, nil
	}
	b.LookupCount, b.FirstSeen, b.LastLookedUp = 1, now, now
	f.books[b.ISBN13] = b
	return b, nil
}

type fakeFetcher struct {
	mu    sync.Mutex
	book  catalog.Book
	err   error
	calls int
}

func (f *fakeFetcher) Lookup(_ context.Context, code barcode.Code) (catalog.Book, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.err != nil {
		return catalog.Book{}, f.err
	}
	b := f.book
	b.ISBN13, b.ISBN10 = code.ISBN13, code.ISBN10
	return b, nil
}

func newService(c *fakeCatalog, f *fakeFetcher) *Service {
	return &Service{Catalog: c, Fetcher: f, Now: func() time.Time { return testNow }}
}

func orwellFetcher() *fakeFetcher {
	return &fakeFetcher{book: catalog.Book{Title: "Nineteen Eighty-Four", Authors: []string{"George Orwell"}}}
}

func TestLookupNewBook(t *testing.T) {
	c, f := newFakeCatalog(), orwellFetcher()
	got, err := newService(c, f).Lookup(context.Background(), "9780141036144")
	if err != nil {
		t.Fatal(err)
	}
	if got.Source != SourceGoogleBooks || got.Book.LookupCount != 1 || got.Book.Title != "Nineteen Eighty-Four" {
		t.Errorf("got %+v", got)
	}
	if got.Book.ISBN13 != "9780141036144" || got.Book.ISBN10 != "0141036141" {
		t.Errorf("ISBNs %q %q", got.Book.ISBN13, got.Book.ISBN10)
	}
	if _, ok := c.books["9780141036144"]; !ok {
		t.Error("book not stored")
	}
}

func TestLookupKnownBook(t *testing.T) {
	c, f := newFakeCatalog(), orwellFetcher()
	s := newService(c, f)
	ctx := context.Background()
	for i, code := range []string{"9780141036144", "9780141036144", "0141036141", "978-0-14-103614-4", "978014103614451299"} {
		got, err := s.Lookup(ctx, code)
		if err != nil {
			t.Fatalf("lookup %d (%s): %v", i+1, code, err)
		}
		if got.Book.LookupCount != i+1 {
			t.Errorf("lookup %d (%s): count %d, want %d", i+1, code, got.Book.LookupCount, i+1)
		}
		wantSource := SourceCatalog
		if i == 0 {
			wantSource = SourceGoogleBooks
		}
		if got.Source != wantSource {
			t.Errorf("lookup %d: source %s, want %s", i+1, got.Source, wantSource)
		}
	}
	if f.calls != 1 {
		t.Errorf("Google Books called %d times, want 1", f.calls)
	}
	if len(c.books) != 1 {
		t.Errorf("%d rows, want 1", len(c.books))
	}
}

func TestLookupKnownBookWhileGoogleBooksDown(t *testing.T) {
	c, f := newFakeCatalog(), orwellFetcher()
	s := newService(c, f)
	if _, err := s.Lookup(context.Background(), "9780141036144"); err != nil {
		t.Fatal(err)
	}
	f.err = googlebooks.ErrUnavailable
	got, err := s.Lookup(context.Background(), "9780141036144")
	if err != nil || got.Book.LookupCount != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestLookupErrors(t *testing.T) {
	tests := []struct {
		name        string
		code        string
		catalogErr  error
		fetchErr    error
		want        error
		wantFetched bool
	}{
		{name: "invalid", code: "12345", want: ErrInvalid},
		{name: "too long", code: "978014103614400000000000000000000", want: ErrInvalid},
		{name: "not a book", code: "883929247318", want: ErrNotSupported},
		{name: "not found", code: "9780141036144", fetchErr: googlebooks.ErrNotFound, want: googlebooks.ErrNotFound, wantFetched: true},
		{name: "google books unavailable", code: "9780141036144", fetchErr: googlebooks.ErrUnavailable, want: googlebooks.ErrUnavailable, wantFetched: true},
		{name: "google books rejected", code: "9780141036144", fetchErr: googlebooks.ErrRejected, want: googlebooks.ErrRejected, wantFetched: true},
		{name: "catalog down", code: "9780141036144", catalogErr: errors.New("disk I/O error"), want: ErrUnavailable},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c, f := newFakeCatalog(), orwellFetcher()
			c.err, f.err = tc.catalogErr, tc.fetchErr
			_, err := newService(c, f).Lookup(context.Background(), tc.code)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if fetched := f.calls > 0; fetched != tc.wantFetched {
				t.Errorf("Google Books called = %v, want %v", fetched, tc.wantFetched)
			}
			if c.writes != 0 {
				t.Errorf("%d catalog writes, want 0", c.writes)
			}
		})
	}
}

// TestConcurrentFirstLookupsRealCatalog runs 100 lookups of one new ISBN at the
// same moment through the real SQLite catalog (spec US2.4, SC-003).
func TestConcurrentFirstLookupsRealCatalog(t *testing.T) {
	store, err := catalog.Open(context.Background(), filepath.Join(t.TempDir(), "mimir.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	f := orwellFetcher()
	s := &Service{Catalog: store, Fetcher: f, Now: func() time.Time { return testNow }}

	const n = 100
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for range n {
		wg.Go(func() {
			if _, err := s.Lookup(context.Background(), "9780141036144"); err != nil {
				errs <- err
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("Lookup: %v", err)
	}
	got, err := s.Lookup(context.Background(), "9780141036144")
	if err != nil {
		t.Fatal(err)
	}
	if got.Book.LookupCount != n+1 || got.Source != SourceCatalog {
		t.Errorf("count %d source %s, want %d from catalog", got.Book.LookupCount, got.Source, n+1)
	}
	if f.calls < 1 || f.calls > n {
		t.Errorf("Google Books called %d times, want 1..%d", f.calls, n)
	}
}

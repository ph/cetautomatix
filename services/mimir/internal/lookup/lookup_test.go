package lookup

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ph/cetautomatix/services/mimir/internal/barcode"
	"github.com/ph/cetautomatix/services/mimir/internal/catalog"
	"github.com/ph/cetautomatix/services/mimir/internal/googlebooks"
	"github.com/ph/cetautomatix/services/mimir/internal/openlibrary"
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

// Spec 005: Open Library as the fallback.

func fallbackService(c *fakeCatalog, gb, ol *fakeFetcher) *Service {
	s := newService(c, gb)
	s.Fallback = ol
	return s
}

func asterixFallback() *fakeFetcher {
	// The fake returns other ISBNs on purpose: the stored book must carry the scanned ones.
	return &fakeFetcher{book: catalog.Book{Title: "Idéfix", Authors: []string{"René Goscinny", "Albert Uderzo"}}}
}

func TestLookupFallback(t *testing.T) {
	c, gb, ol := newFakeCatalog(), &fakeFetcher{err: googlebooks.ErrNotFound}, asterixFallback()
	s := fallbackService(c, gb, ol)
	res, err := s.Lookup(t.Context(), "2014002002") // the ISBN-10 form
	if err != nil {
		t.Fatal(err)
	}
	if res.Source != SourceOpenLibrary || res.Fallback != FallbackFound || res.Book.LookupCount != 1 ||
		res.Book.ISBN13 != "9782014002003" || res.Book.ISBN10 != "2014002002" || res.Book.Title != "Idéfix" {
		t.Errorf("result %+v", res)
	}
	if stored := c.books["9782014002003"]; stored.Title != "Idéfix" || stored.ISBN10 != "2014002002" {
		t.Errorf("stored %+v", stored)
	}
	res, err = s.Lookup(t.Context(), "9782014002003")
	if err != nil || res.Source != SourceCatalog || res.Book.LookupCount != 2 || res.Fallback != "" {
		t.Errorf("second lookup %+v, %v; want a catalog hit with count 2", res, err)
	}
	if gb.calls != 1 || ol.calls != 1 {
		t.Errorf("Google Books called %d times, Open Library %d; want 1 and 1", gb.calls, ol.calls)
	}
}

// TestFallbackNotUsed lists every case in which Open Library must not be asked (FR-002, SC-008).
func TestFallbackNotUsed(t *testing.T) {
	tests := []struct {
		name   string
		code   string
		gbErr  error
		stored bool
	}{
		{name: "invalid code", code: "123"},
		{name: "not a book", code: "036000291452"},
		{name: "stored book", code: "9782014002003", stored: true},
		{name: "google books hit", code: "9782014002003"},
		{name: "google books unavailable", code: "9782014002003", gbErr: googlebooks.ErrUnavailable},
		{name: "google books rejected the key", code: "9782014002003", gbErr: googlebooks.ErrRejected},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, gb, ol := newFakeCatalog(), orwellFetcher(), asterixFallback()
			gb.err = tt.gbErr
			if tt.stored {
				c.books["9782014002003"] = catalog.Book{ISBN13: "9782014002003", Title: "Idéfix", LookupCount: 1}
			}
			res, _ := fallbackService(c, gb, ol).Lookup(t.Context(), tt.code)
			if ol.calls != 0 || res.Fallback != "" {
				t.Errorf("Open Library called %d times, Fallback %q; want 0 and \"\"", ol.calls, res.Fallback)
			}
		})
	}
}

func TestFallbackNotFound(t *testing.T) {
	c := newFakeCatalog()
	s := fallbackService(c, &fakeFetcher{err: googlebooks.ErrNotFound}, &fakeFetcher{err: openlibrary.ErrNotFound})
	res, err := s.Lookup(t.Context(), "9791099999993")
	if !errors.Is(err, openlibrary.ErrNotFound) || res.Fallback != FallbackNotFound || res.Source != SourceOpenLibrary {
		t.Errorf("result %+v, err %v", res, err)
	}
	if c.writes != 0 || len(c.books) != 0 {
		t.Errorf("%d writes, %d books; want nothing stored", c.writes, len(c.books))
	}
}

func TestNilFallback(t *testing.T) {
	s := newService(newFakeCatalog(), &fakeFetcher{err: googlebooks.ErrNotFound})
	res, err := s.Lookup(t.Context(), "9782014002003")
	if !errors.Is(err, googlebooks.ErrNotFound) || res.Source != SourceGoogleBooks || res.Fallback != "" {
		t.Errorf("result %+v, err %v; want today's not found", res, err)
	}
}

// TestFallbackUnavailable: Open Library trouble answers "temporarily unavailable" and stores
// nothing (spec 005 US2, FR-005, FR-008).
func TestFallbackUnavailable(t *testing.T) {
	for _, olErr := range []error{openlibrary.ErrUnavailable, errors.New("boom")} {
		t.Run(olErr.Error(), func(t *testing.T) {
			c := newFakeCatalog()
			c.books["9780141036144"] = catalog.Book{ISBN13: "9780141036144", Title: "1984", LookupCount: 4}
			s := fallbackService(c, &fakeFetcher{err: googlebooks.ErrNotFound}, &fakeFetcher{err: olErr})
			res, err := s.Lookup(t.Context(), "9782014002003")
			if !errors.Is(err, openlibrary.ErrUnavailable) || res.Fallback != FallbackUnavailable {
				t.Errorf("result %+v, err %v", res, err)
			}
			if c.writes != 0 || len(c.books) != 1 || c.books["9780141036144"].LookupCount != 4 {
				t.Errorf("catalog changed: %d writes, %v", c.writes, c.books)
			}
		})
	}
}

// slowFetcher waits d (or until ctx ends), then returns err, or ctx's error when ctx ended first.
type slowFetcher struct {
	d   time.Duration
	err error
}

func (f slowFetcher) Lookup(ctx context.Context, _ barcode.Code) (catalog.Book, error) {
	t := time.NewTimer(f.d)
	defer t.Stop()
	select {
	case <-t.C:
		return catalog.Book{}, f.err
	case <-ctx.Done():
		return catalog.Book{}, ctx.Err()
	}
}

// TestLookupDeadline: with Google Books using its whole 2.5 s and Open Library never answering,
// the lookup still ends within 7.5 s (spec 005 FR-010, SC-005).
func TestLookupDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &Service{
			Catalog:  newFakeCatalog(),
			Fetcher:  slowFetcher{d: googlebooks.DefaultTimeout, err: googlebooks.ErrNotFound},
			Fallback: slowFetcher{d: time.Hour},
			Now:      func() time.Time { return testNow },
		}
		start := time.Now()
		res, err := s.Lookup(t.Context(), "9782014002003")
		if d := time.Since(start); d > 7500*time.Millisecond {
			t.Errorf("lookup took %v, want at most 7.5s", d)
		}
		if !errors.Is(err, openlibrary.ErrUnavailable) || res.Fallback != FallbackUnavailable {
			t.Errorf("result %+v, err %v", res, err)
		}
	})
}

// TestConcurrentFallbackRealCatalog: 100 simultaneous first lookups of a book only Open Library
// has give one record counted 100 times and one Open Library request (spec 005 SC-007).
func TestConcurrentFallbackRealCatalog(t *testing.T) {
	store, err := catalog.Open(context.Background(), filepath.Join(t.TempDir(), "mimir.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	answer, err := os.ReadFile(filepath.Join("..", "openlibrary", "testdata", "details-9782070612758.json"))
	if err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		<-release
		_, _ = w.Write(answer)
	}))
	t.Cleanup(srv.Close)
	s := &Service{
		Catalog:  store,
		Fetcher:  &fakeFetcher{err: googlebooks.ErrNotFound},
		Fallback: &openlibrary.Client{BaseURL: srv.URL, HTTP: srv.Client()},
		Now:      func() time.Time { return testNow },
	}

	const n = 100
	var wg sync.WaitGroup
	results := make(chan Result, n)
	for range n {
		wg.Go(func() {
			res, err := s.Lookup(context.Background(), "9782070612758")
			if err != nil {
				t.Error(err)
			}
			results <- res
		})
	}
	time.Sleep(200 * time.Millisecond) // let every lookup join the one fetch
	close(release)
	wg.Wait()
	close(results)
	for res := range results {
		if res.Source != SourceOpenLibrary || res.Book.Title != "Le Petit Prince" {
			t.Errorf("result %+v", res)
		}
	}
	if r := requests.Load(); r != 1 {
		t.Errorf("%d Open Library requests, want 1", r)
	}
	got, err := s.Lookup(context.Background(), "9782070612758")
	if err != nil || got.Source != SourceCatalog || got.Book.LookupCount != n+1 {
		t.Errorf("then %+v, %v; want a catalog hit with count %d", got, err, n+1)
	}
}

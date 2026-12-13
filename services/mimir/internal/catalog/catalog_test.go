package catalog

import (
	"context"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"
)

var (
	t0 = time.Date(2026, 12, 13, 15, 4, 5, 0, time.UTC)
	t1 = t0.Add(time.Hour)
)

func openTest(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "mimir.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return s
}

func orwell() Book {
	return Book{
		ISBN13:        "9780141036144",
		ISBN10:        "0141036141",
		Title:         "Nineteen Eighty-Four",
		Subtitle:      "A Novel",
		Authors:       []string{"George Orwell"},
		Publisher:     "Penguin UK",
		PublishedDate: "2008",
		PageCount:     384,
		Language:      "en",
		CoverURL:      "https://books.google.com/books/content?id=abc&img=1",
	}
}

func TestInsertOrIncrement(t *testing.T) {
	t.Run("new book is stored with every field and a count of 1", func(t *testing.T) {
		s := openTest(t)
		got, err := s.InsertOrIncrement(context.Background(), orwell(), t0)
		if err != nil {
			t.Fatalf("InsertOrIncrement: %v", err)
		}
		want := orwell()
		want.LookupCount, want.FirstSeen, want.LastLookedUp = 1, t0, t0
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got  %+v\nwant %+v", got, want)
		}
	})

	t.Run("missing fields are stored empty and authors as an empty list", func(t *testing.T) {
		s := openTest(t)
		got, err := s.InsertOrIncrement(context.Background(), Book{ISBN13: "9791032305690"}, t0)
		if err != nil {
			t.Fatalf("InsertOrIncrement: %v", err)
		}
		if got.Authors == nil || len(got.Authors) != 0 {
			t.Errorf("Authors = %#v, want empty non-nil list", got.Authors)
		}
		if got.Title != "" || got.ISBN10 != "" || got.PageCount != 0 || got.CoverURL != "" {
			t.Errorf("got %+v, want empty fields", got)
		}
	})

	t.Run("existing book is counted and keeps its first details", func(t *testing.T) {
		s := openTest(t)
		ctx := context.Background()
		if _, err := s.InsertOrIncrement(ctx, orwell(), t0); err != nil {
			t.Fatal(err)
		}
		other := orwell()
		other.Title = "different"
		got, err := s.InsertOrIncrement(ctx, other, t1)
		if err != nil {
			t.Fatal(err)
		}
		if got.LookupCount != 2 || got.Title != "Nineteen Eighty-Four" {
			t.Errorf("count %d title %q, want 2 and the first title", got.LookupCount, got.Title)
		}
		if !got.FirstSeen.Equal(t0) || !got.LastLookedUp.Equal(t1) {
			t.Errorf("first seen %v last %v, want %v and %v", got.FirstSeen, got.LastLookedUp, t0, t1)
		}
	})

	t.Run("concurrent first lookups leave one row with every count", func(t *testing.T) {
		s := openTest(t)
		const n = 100
		var wg sync.WaitGroup
		errs := make(chan error, n)
		for range n {
			wg.Go(func() {
				if _, err := s.InsertOrIncrement(context.Background(), orwell(), t0); err != nil {
					errs <- err
				}
			})
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Fatalf("InsertOrIncrement: %v", err)
		}
		got, ok, err := s.Increment(context.Background(), "9780141036144", t1)
		if err != nil || !ok {
			t.Fatalf("Increment: %v, found %v", err, ok)
		}
		if got.LookupCount != n+1 {
			t.Errorf("count = %d, want %d", got.LookupCount, n+1)
		}
	})
}

func TestIncrement(t *testing.T) {
	t.Run("existing book is counted and returned", func(t *testing.T) {
		s := openTest(t)
		ctx := context.Background()
		if _, err := s.InsertOrIncrement(ctx, orwell(), t0); err != nil {
			t.Fatal(err)
		}
		got, ok, err := s.Increment(ctx, "9780141036144", t1)
		if err != nil || !ok {
			t.Fatalf("Increment: %v, found %v", err, ok)
		}
		if got.LookupCount != 2 || !got.LastLookedUp.Equal(t1) || !got.FirstSeen.Equal(t0) {
			t.Errorf("got %+v", got)
		}
		if got.Title != "Nineteen Eighty-Four" || len(got.Authors) != 1 {
			t.Errorf("details not returned: %+v", got)
		}
	})

	t.Run("missing book is reported and nothing is created", func(t *testing.T) {
		s := openTest(t)
		ctx := context.Background()
		if _, ok, err := s.Increment(ctx, "9780141036144", t0); err != nil || ok {
			t.Fatalf("Increment = found %v, %v; want not found", ok, err)
		}
		got, err := s.InsertOrIncrement(ctx, orwell(), t1)
		if err != nil {
			t.Fatal(err)
		}
		if got.LookupCount != 1 {
			t.Errorf("count = %d, want 1: the failed increment must not create a row", got.LookupCount)
		}
	})
}

func TestOpenTwiceKeepsData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mimir.db")
	ctx := context.Background()
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.InsertOrIncrement(ctx, orwell(), t0); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if _, ok, err := s.Increment(ctx, "9780141036144", t1); err != nil || !ok {
		t.Fatalf("book lost after reopening: found %v, %v", ok, err)
	}
}

func TestOpenRejectsAmbiguousPaths(t *testing.T) {
	for _, p := range []string{"", "a?mode=ro", "a#b"} {
		if s, err := Open(context.Background(), p); err == nil {
			_ = s.Close()
			t.Errorf("Open(%q) succeeded, want an error", p)
		}
	}
}

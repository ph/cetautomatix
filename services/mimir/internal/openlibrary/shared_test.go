package openlibrary

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ph/cetautomatix/services/mimir/internal/catalog"
)

func TestGate(t *testing.T) {
	t.Run("spaces starts", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			g := &gate{interval: time.Second}
			start := time.Now()
			var starts []time.Duration
			for range 3 {
				if err := g.wait(t.Context()); err != nil {
					t.Fatal(err)
				}
				starts = append(starts, time.Since(start))
			}
			want := []time.Duration{0, time.Second, 2 * time.Second}
			for i := range want {
				if starts[i] != want[i] {
					t.Errorf("start %d at %v, want %v", i, starts[i], want[i])
				}
			}
		})
	})
	t.Run("deadline before turn", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			g := &gate{interval: time.Second}
			_ = g.wait(t.Context()) // takes 0s; next turn at 1s
			ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
			defer cancel()
			start := time.Now()
			if err := g.wait(ctx); !errors.Is(err, ErrUnavailable) {
				t.Fatalf("err = %v, want ErrUnavailable", err)
			}
			if d := time.Since(start); d != 0 {
				t.Errorf("waited %v before giving up", d)
			}
			// The refused caller didn't take the 1s turn.
			if err := g.wait(t.Context()); err != nil {
				t.Fatal(err)
			}
			if d := time.Since(start); d != time.Second {
				t.Errorf("next caller started at %v, want 1s", d)
			}
		})
	})
	t.Run("cancelled while waiting", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			g := &gate{interval: time.Second}
			_ = g.wait(t.Context())
			ctx, cancel := context.WithCancel(t.Context())
			go func() { time.Sleep(200 * time.Millisecond); cancel() }()
			if err := g.wait(ctx); !errors.Is(err, ErrUnavailable) {
				t.Fatalf("err = %v, want ErrUnavailable", err)
			}
			start := time.Now()
			if err := g.wait(t.Context()); err != nil {
				t.Fatal(err)
			}
			if d := time.Since(start); d != 800*time.Millisecond {
				t.Errorf("next caller waited %v, want 800ms (the freed 1s turn)", d)
			}
		})
	})
}

func TestFlight(t *testing.T) {
	t.Run("one call for simultaneous callers", func(t *testing.T) {
		var f flight
		var calls atomic.Int32
		release := make(chan struct{})
		fn := func() (catalog.Book, error) {
			calls.Add(1)
			<-release
			return catalog.Book{Title: "Idéfix"}, nil
		}
		var wg sync.WaitGroup
		results := make(chan catalog.Book, 100)
		for range 100 {
			wg.Go(func() {
				b, err := f.do(t.Context(), "k", fn)
				if err != nil {
					t.Error(err)
				}
				results <- b
			})
		}
		time.Sleep(50 * time.Millisecond)
		close(release)
		wg.Wait()
		close(results)
		if n := calls.Load(); n != 1 {
			t.Errorf("fn ran %d times, want 1", n)
		}
		for b := range results {
			if b.Title != "Idéfix" {
				t.Errorf("got %+v", b)
			}
		}
	})
	t.Run("a success is shared for a while after it ends", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			var f flight
			calls := 0
			fn := func() (catalog.Book, error) { calls++; return catalog.Book{Title: "Idéfix"}, nil }
			for _, wait := range []time.Duration{0, keepFor - time.Second} {
				time.Sleep(wait)
				if b, err := f.do(t.Context(), "k", fn); err != nil || b.Title != "Idéfix" || calls != 1 {
					t.Fatalf("after %v: %+v, %v, %d calls; want the shared book, 1 call", wait, b, err, calls)
				}
			}
			time.Sleep(time.Second) // keepFor has passed since the fetch ended
			synctest.Wait()
			if _, err := f.do(t.Context(), "k", fn); err != nil || calls != 2 {
				t.Errorf("after keepFor: err %v, %d calls; want a new fetch", err, calls)
			}
		})
	})
	t.Run("a failure is not kept", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			var f flight
			calls := 0
			fn := func() (catalog.Book, error) { calls++; return catalog.Book{}, ErrNotFound }
			for i := range 2 {
				if _, err := f.do(t.Context(), "k", fn); !errors.Is(err, ErrNotFound) || calls != i+1 {
					t.Errorf("call %d: err %v, %d fetches", i+1, err, calls)
				}
				synctest.Wait()
			}
		})
	})
	t.Run("a caller giving up doesn't stop the others", func(t *testing.T) {
		var f flight
		release := make(chan struct{})
		fn := func() (catalog.Book, error) { <-release; return catalog.Book{Title: "x"}, nil }
		ctx, cancel := context.WithCancel(t.Context())
		gaveUp := make(chan error, 1)
		go func() { _, err := f.do(ctx, "k", fn); gaveUp <- err }()
		other := make(chan catalog.Book, 1)
		time.Sleep(20 * time.Millisecond)
		go func() { b, _ := f.do(t.Context(), "k", fn); other <- b }()
		time.Sleep(20 * time.Millisecond)
		cancel()
		if err := <-gaveUp; !errors.Is(err, ErrUnavailable) {
			t.Errorf("cancelled caller: %v", err)
		}
		close(release)
		if b := <-other; b.Title != "x" {
			t.Errorf("other caller got %+v", b)
		}
	})
}

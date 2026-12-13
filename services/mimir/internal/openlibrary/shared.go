package openlibrary

import (
	"context"
	"sync"
	"time"

	"github.com/ph/cetautomatix/services/mimir/internal/catalog"
)

// gate spaces the starts of Open Library requests at least interval apart, process-wide
// (research R4).
type gate struct {
	mu       sync.Mutex
	interval time.Duration
	next     time.Time // earliest start for the next request
}

// wait blocks until the caller's turn. It gives up at once with ErrUnavailable when ctx's
// deadline comes before that turn, freeing the turn for later callers.
func (g *gate) wait(ctx context.Context) error {
	g.mu.Lock()
	start := time.Now()
	if g.next.After(start) {
		start = g.next
	}
	if d, ok := ctx.Deadline(); ok && d.Before(start) {
		g.mu.Unlock()
		return ErrUnavailable
	}
	prev := g.next
	g.next = start.Add(g.interval)
	g.mu.Unlock()

	if delay := time.Until(start); delay > 0 {
		t := time.NewTimer(delay)
		defer t.Stop()
		select {
		case <-t.C:
		case <-ctx.Done():
			g.mu.Lock()
			if g.next.Equal(start.Add(g.interval)) { // nobody reserved after us
				g.next = prev
			}
			g.mu.Unlock()
			return ErrUnavailable
		}
	}
	return nil
}

// keepFor is how long a successful fetch's book stays shared after the fetch ends. A lookup
// that missed the catalog just before the first caller stored the book reaches the flight a
// moment later; without this it would fetch the same book again.
const keepFor = time.Minute

// flight shares one fetch among simultaneous lookups of the same ISBN (research R5).
type flight struct {
	mu    sync.Mutex
	calls map[string]*call
}

type call struct {
	done chan struct{}
	book catalog.Book
	err  error
}

// do runs fn once for all callers with the same key that arrive while it runs, or within
// keepFor after it succeeded. A failure is forgotten at once, so the next caller tries again.
// A caller whose ctx ends first stops waiting with ErrUnavailable; fn keeps running for the
// others.
func (f *flight) do(ctx context.Context, key string, fn func() (catalog.Book, error)) (catalog.Book, error) {
	f.mu.Lock()
	if f.calls == nil {
		f.calls = map[string]*call{}
	}
	c, ok := f.calls[key]
	if !ok {
		c = &call{done: make(chan struct{})}
		f.calls[key] = c
		go func() {
			c.book, c.err = fn()
			close(c.done)
			if c.err != nil {
				f.forget(key, c)
				return
			}
			time.AfterFunc(keepFor, func() { f.forget(key, c) })
		}()
	}
	f.mu.Unlock()

	select {
	case <-c.done:
		return c.book, c.err
	case <-ctx.Done():
		return catalog.Book{}, ErrUnavailable
	}
}

// forget drops c, unless a newer call has replaced it.
func (f *flight) forget(key string, c *call) {
	f.mu.Lock()
	if f.calls[key] == c {
		delete(f.calls, key)
	}
	f.mu.Unlock()
}

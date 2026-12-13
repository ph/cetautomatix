package session

import (
	"context"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/ph/cetautomatix/cmd/mimir-cli/internal/scan"
	"github.com/ph/cetautomatix/services/mimir/client"
)

// gate is a fake lookup: each code waits until the test releases it, or until its context
// is cancelled. Codes starting with "x" fail, others are books.
type gate struct {
	mu      sync.Mutex
	release map[string]chan struct{}
}

func newGate() *gate { return &gate{release: map[string]chan struct{}{}} }

func (g *gate) ch(code string) chan struct{} {
	g.mu.Lock()
	defer g.mu.Unlock()
	c, ok := g.release[code]
	if !ok {
		c = make(chan struct{})
		g.release[code] = c
	}
	return c
}

func (g *gate) lookup(ctx context.Context, code string) scan.Result {
	select {
	case <-g.ch(code):
	case <-ctx.Done():
		return scan.Result{Code: code, Failure: &scan.Failure{Reason: scan.Cancelled}}
	}
	if code[0] == 'x' {
		return scan.Result{Code: code, Failure: &scan.Failure{Reason: scan.NotFound}}
	}
	return scan.Result{Code: code, Book: &client.Book{Title: code}}
}

// finish releases code and waits until the engine has recorded it.
func (g *gate) finish(t *testing.T, e *Engine, code string) {
	t.Helper()
	close(g.ch(code))
	deadline := time.After(2 * time.Second)
	for {
		for _, en := range e.Entries() {
			if en.Code == code && en.Done {
				return
			}
		}
		select {
		case <-e.Updates():
		case <-time.After(10 * time.Millisecond):
		case <-deadline:
			t.Fatalf("%s did not finish", code)
		}
	}
}

func codes(entries []Entry) []string {
	var out []string
	for _, e := range entries {
		out = append(out, e.Code)
	}
	return out
}

func TestReleasedInScanOrder(t *testing.T) {
	g := newGate()
	e := New(context.Background(), g.lookup)
	for i, c := range []string{"a", "xb", "c"} {
		if got := e.Submit(c); got != i+1 {
			t.Fatalf("Submit(%s) = %d, want %d", c, got, i+1)
		}
	}
	if c := e.Counts(); c != (Counts{Scanned: 3}) || e.Pending() != 3 {
		t.Fatalf("start: counts %+v pending %d", c, e.Pending())
	}

	g.finish(t, e, "c")
	if got := e.Released(); len(got) != 0 {
		t.Errorf("after c: released %v, want none", codes(got))
	}
	g.finish(t, e, "a")
	if got := codes(e.Released()); len(got) != 1 || got[0] != "a" {
		t.Errorf("after a: released %v, want [a]", got)
	}
	all := e.Entries()
	if !all[0].Done || all[1].Done || !all[2].Done {
		t.Errorf("after a: entries %+v", all)
	}
	if c := e.Counts(); c != (Counts{Scanned: 3, Found: 2}) {
		t.Errorf("after a: counts %+v", c)
	}
	g.finish(t, e, "xb")
	if got := codes(e.Released()); len(got) != 3 || got[0] != "a" || got[1] != "xb" || got[2] != "c" {
		t.Errorf("after xb: released %v", got)
	}
	if c := e.Counts(); c != (Counts{Scanned: 3, Found: 2, Failed: 1}) || e.Pending() != 0 {
		t.Errorf("end: counts %+v pending %d", c, e.Pending())
	}
}

func TestQuitWaitsForLookups(t *testing.T) {
	g := newGate()
	e := New(context.Background(), g.lookup)
	e.Submit("a")
	e.Quit()
	if got := e.Submit("b"); got != 0 {
		t.Errorf("Submit after Quit = %d, want 0", got)
	}
	if n := len(e.Entries()); n != 1 {
		t.Errorf("entries after Quit: %d, want 1", n)
	}
	waited := make(chan struct{})
	go func() { e.Wait(); close(waited) }()
	select {
	case <-waited:
		t.Fatal("Wait returned with a lookup in progress")
	case <-time.After(50 * time.Millisecond):
	}
	g.finish(t, e, "a")
	select {
	case <-waited:
	case <-time.After(2 * time.Second):
		t.Fatal("Wait did not return")
	}
}

func TestCancel(t *testing.T) {
	g := newGate()
	e := New(context.Background(), g.lookup)
	e.Submit("a")
	e.Submit("b")
	g.finish(t, e, "a")
	e.Cancel()
	e.Wait()
	if c := e.Counts(); c != (Counts{Scanned: 2, Found: 1, Failed: 1}) {
		t.Errorf("counts %+v", c)
	}
	if r := e.Entries()[1].Result; r.Failure == nil || r.Failure.Reason != scan.Cancelled {
		t.Errorf("b: %+v, want cancelled", r)
	}
	if got := e.Submit("c"); got != 0 {
		t.Errorf("Submit after Cancel = %d", got)
	}
}

func TestConcurrentSubmits(t *testing.T) {
	e := New(context.Background(), func(_ context.Context, code string) scan.Result {
		return scan.Result{Code: code, Book: &client.Book{}}
	})
	var wg sync.WaitGroup
	seen := make([]int, 100)
	for i := range 100 {
		wg.Go(func() { seen[i] = e.Submit(strconv.Itoa(i)) })
	}
	wg.Wait()
	e.Wait()
	indexes := map[int]bool{}
	for _, n := range seen {
		if n < 1 || n > 100 || indexes[n] {
			t.Fatalf("index %d out of range or repeated", n)
		}
		indexes[n] = true
	}
	if c := e.Counts(); c != (Counts{Scanned: 100, Found: 100}) || len(e.Released()) != 100 {
		t.Errorf("counts %+v released %d", c, len(e.Released()))
	}
}

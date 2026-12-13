// Package session holds the state of an interactive session: lookups running at the same
// time, results released in scan order, the counts, quitting and cancelling (research R5).
// The Bubble Tea UI and the plain session share it.
package session

import (
	"context"
	"sync"

	"github.com/ph/cetautomatix/cmd/mimir-cli/internal/scan"
)

// LookupFunc looks up one code. It must return once ctx is cancelled.
type LookupFunc func(ctx context.Context, code string) scan.Result

// Entry is one submitted code. Result is valid once Done.
type Entry struct {
	Index  int // 1-based, in submission order
	Code   string
	Done   bool
	Result scan.Result
}

// Counts are the session's running totals. Scanned - Found - Failed are still waiting.
type Counts struct {
	Scanned, Found, Failed int
}

// Engine runs a session's lookups. It is safe for concurrent use.
type Engine struct {
	ctx    context.Context
	cancel context.CancelFunc
	lookup LookupFunc

	mu        sync.Mutex
	entries   []Entry
	accepting bool
	pending   int
	wg        sync.WaitGroup
	updates   chan struct{}
}

// New returns an engine whose lookups run under parent.
func New(parent context.Context, lookup LookupFunc) *Engine {
	ctx, cancel := context.WithCancel(parent)
	return &Engine{
		ctx:       ctx,
		cancel:    cancel,
		lookup:    lookup,
		accepting: true,
		updates:   make(chan struct{}, 1),
	}
}

// Submit starts looking up code and returns its index, or 0 once the engine has stopped
// accepting input.
func (e *Engine) Submit(code string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.accepting {
		return 0
	}
	index := len(e.entries) + 1
	e.entries = append(e.entries, Entry{Index: index, Code: code})
	e.pending++
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		r := e.lookup(e.ctx, code)
		e.mu.Lock()
		e.entries[index-1].Done = true
		e.entries[index-1].Result = r
		e.pending--
		e.mu.Unlock()
		e.notify()
	}()
	return index
}

// notify signals Updates without ever blocking: one pending signal stands for any number of
// changes, and readers look at the state again.
func (e *Engine) notify() {
	select {
	case e.updates <- struct{}{}:
	default:
	}
}

// Updates receives a value after one or more lookups finish.
func (e *Engine) Updates() <-chan struct{} { return e.updates }

// Entries returns a copy of every entry, in index order.
func (e *Engine) Entries() []Entry {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]Entry(nil), e.entries...)
}

// Released returns the entries that can be shown in scan order: the longest run of finished
// entries from the first.
func (e *Engine) Released() []Entry {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := 0
	for n < len(e.entries) && e.entries[n].Done {
		n++
	}
	return append([]Entry(nil), e.entries[:n]...)
}

// Counts returns the running totals; cancelled lookups count as failed.
func (e *Engine) Counts() Counts {
	e.mu.Lock()
	defer e.mu.Unlock()
	c := Counts{Scanned: len(e.entries)}
	for _, en := range e.entries {
		switch {
		case !en.Done:
		case en.Result.Found():
			c.Found++
		default:
			c.Failed++
		}
	}
	return c
}

// Pending returns the number of lookups still waiting for an answer.
func (e *Engine) Pending() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.pending
}

// Quit stops accepting input. Lookups in progress carry on.
func (e *Engine) Quit() {
	e.mu.Lock()
	e.accepting = false
	e.mu.Unlock()
}

// Cancel stops accepting input and cancels every lookup in progress; they end as cancelled.
func (e *Engine) Cancel() {
	e.Quit()
	e.cancel()
}

// Wait blocks until no lookup is in progress.
func (e *Engine) Wait() { e.wg.Wait() }

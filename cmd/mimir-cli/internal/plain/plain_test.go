package plain

import (
	"bytes"
	"context"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ph/cetautomatix/cmd/mimir-cli/internal/scan"
	"github.com/ph/cetautomatix/cmd/mimir-cli/internal/session"
	"github.com/ph/cetautomatix/services/mimir/client"
)

type fake struct {
	mu      sync.Mutex
	release map[string]chan struct{}
}

func (f *fake) ch(code string) chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.release == nil {
		f.release = map[string]chan struct{}{}
	}
	c, ok := f.release[code]
	if !ok {
		c = make(chan struct{})
		f.release[code] = c
	}
	return c
}

func (f *fake) lookup(ctx context.Context, code string) scan.Result {
	select {
	case <-f.ch(code):
		return scan.Result{Code: code, Book: &client.Book{Title: "T" + code, LookupCount: 1, Source: client.Catalog}}
	case <-ctx.Done():
		return scan.Result{Code: code, Failure: &scan.Failure{Reason: scan.Cancelled}}
	}
}

// syncBuffer is a bytes.Buffer safe to read while Run writes to it.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

type harness struct {
	f    *fake
	e    *session.Engine
	in   *io.PipeWriter
	out  *syncBuffer
	sig  chan os.Signal
	done chan int
}

func start(t *testing.T) *harness {
	t.Helper()
	pr, pw := io.Pipe()
	h := &harness{f: &fake{}, in: pw, out: &syncBuffer{}, sig: make(chan os.Signal, 2), done: make(chan int, 1)}
	h.e = session.New(context.Background(), h.f.lookup)
	t.Cleanup(func() { _ = pw.Close(); h.e.Cancel(); h.e.Wait() })
	go func() { h.done <- Run(pr, h.out, h.e, 8080, h.sig) }()
	return h
}

func (h *harness) typeLine(t *testing.T, line string) {
	t.Helper()
	if _, err := io.WriteString(h.in, line+"\n"); err != nil {
		t.Fatal(err)
	}
}

func (h *harness) waitScanned(t *testing.T, n int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for h.e.Counts().Scanned < n {
		if time.Now().After(deadline) {
			t.Fatalf("scanned %d, want %d", h.e.Counts().Scanned, n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (h *harness) result(t *testing.T) int {
	t.Helper()
	select {
	case status := <-h.done:
		return status
	case <-time.After(2 * time.Second):
		t.Fatalf("Run did not return; output so far:\n%s", h.out.String())
		return -1
	}
}

func TestRowsInScanOrder(t *testing.T) {
	h := start(t)
	h.typeLine(t, "a")
	h.typeLine(t, "  ")
	h.typeLine(t, " b ")
	h.waitScanned(t, 2)
	close(h.f.ch("b"))
	time.Sleep(50 * time.Millisecond)
	if got := h.out.String(); got != "" {
		t.Fatalf("b printed before a: %q", got)
	}
	close(h.f.ch("a"))
	h.typeLine(t, "quit")
	if status := h.result(t); status != 0 {
		t.Errorf("status %d", status)
	}
	want := "✓ a  Ta  ·  #1  ·  in catalog\n✓ b  Tb  ·  #1  ·  in catalog\nscanned 2 · found 2 · failed 0\n"
	if got := h.out.String(); got != want {
		t.Errorf("output\n%q\nwant\n%q", got, want)
	}
}

func TestQuitWaitsAndEOFQuits(t *testing.T) {
	h := start(t)
	h.typeLine(t, "a")
	h.waitScanned(t, 1)
	_ = h.in.Close() // Ctrl+D
	select {
	case <-h.done:
		t.Fatal("returned with a lookup pending")
	case <-time.After(50 * time.Millisecond):
	}
	close(h.f.ch("a"))
	if status := h.result(t); status != 0 || !strings.HasSuffix(h.out.String(), "scanned 1 · found 1 · failed 0\n") {
		t.Errorf("status %d output %q", status, h.out.String())
	}
}

func TestTwoSignalsCancel(t *testing.T) {
	h := start(t)
	h.typeLine(t, "a")
	h.waitScanned(t, 1)
	h.sig <- os.Interrupt
	h.sig <- os.Interrupt
	if status := h.result(t); status != 0 {
		t.Errorf("status %d", status)
	}
	if got := h.out.String(); got != "✗ a  cancelled\nscanned 1 · found 0 · failed 1\n" {
		t.Errorf("output %q", got)
	}
}

package tui

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/ph/cetautomatix/cmd/mimir-cli/internal/scan"
	"github.com/ph/cetautomatix/cmd/mimir-cli/internal/session"
	"github.com/ph/cetautomatix/services/mimir/client"
)

// fake is a lookup the test controls: each code waits until released or cancelled.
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
		return scan.Result{Code: code, Book: &client.Book{Title: "Dune", Authors: []string{"Frank Herbert"}, LookupCount: 1, Source: client.GoogleBooks}}
	case <-ctx.Done():
		return scan.Result{Code: code, Failure: &scan.Failure{Reason: scan.Cancelled}}
	}
}

func newModel(t *testing.T) (Model, *fake, *session.Engine) {
	t.Helper()
	f := &fake{}
	e := session.New(context.Background(), f.lookup)
	t.Cleanup(func() { e.Cancel(); e.Wait() })
	return New(e, 8080), f, e
}

func update(t *testing.T, m Model, msg tea.Msg) (Model, tea.Cmd) {
	t.Helper()
	next, cmd := m.Update(msg)
	return next.(Model), cmd
}

func typeLine(t *testing.T, m Model, line string) (Model, tea.Cmd) {
	t.Helper()
	for _, r := range line {
		m, _ = update(t, m, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return update(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
}

var ctrlC = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}

// isQuit runs cmd, if any, and reports whether it asks the program to quit.
func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

// settle waits until the engine has no lookups in progress, then delivers the update.
func settle(t *testing.T, m Model, e *session.Engine) (Model, tea.Cmd) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for e.Pending() > 0 {
		if time.Now().After(deadline) {
			t.Fatal("lookups did not finish")
		}
		time.Sleep(5 * time.Millisecond)
	}
	return update(t, m, updateMsg{})
}

func TestScanShowsWaitingThenResult(t *testing.T) {
	m, f, e := newModel(t)
	m, _ = typeLine(t, m, "  9780441013593 ")
	if got := m.render(); !strings.Contains(got, "9780441013593  waiting for mimir") || !strings.Contains(got, "scanned 1 · found 0 · failed 0") {
		t.Fatalf("view after scan:\n%s", got)
	}
	close(f.ch("9780441013593"))
	m, cmd := settle(t, m, e)
	if isQuit(cmd) {
		t.Fatal("quit before the user asked")
	}
	got := m.render()
	if !strings.Contains(got, "✓ 9780441013593  Dune — Frank Herbert  ·  #1  ·  new") || !strings.Contains(got, "scanned 1 · found 1 · failed 0") {
		t.Errorf("view after result:\n%s", got)
	}
	if !strings.Contains(got, prompt) {
		t.Error("prompt missing")
	}
}

func TestEmptyLineIgnored(t *testing.T) {
	m, _, e := newModel(t)
	m, _ = typeLine(t, m, "   ")
	m, _ = update(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if n := e.Counts().Scanned; n != 0 {
		t.Errorf("scanned %d, want 0", n)
	}
	_ = m
}

func TestQuitWithNothingPending(t *testing.T) {
	for _, line := range []string{"q", "QUIT", "Quit"} {
		m, _, _ := newModel(t)
		if _, cmd := typeLine(t, m, line); !isQuit(cmd) {
			t.Errorf("%q: did not quit", line)
		}
	}
	m, _, _ := newModel(t)
	if _, cmd := update(t, m, tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}); !isQuit(cmd) {
		t.Error("Ctrl+D on an empty line did not quit")
	}
	m, _, _ = newModel(t)
	if _, cmd := update(t, m, ctrlC); !isQuit(cmd) {
		t.Error("Ctrl+C with nothing pending did not quit")
	}
}

func TestQuitWaitsForPending(t *testing.T) {
	m, f, e := newModel(t)
	m, _ = typeLine(t, m, "9780441013593")
	m, cmd := typeLine(t, m, "q")
	if isQuit(cmd) {
		t.Fatal("quit with a lookup pending")
	}
	if got := m.render(); !strings.Contains(got, "finishing 1 lookups…") || strings.Contains(got, prompt) {
		t.Errorf("draining view:\n%s", got)
	}
	m, _ = typeLine(t, m, "9780141036144") // ignored while draining
	if n := e.Counts().Scanned; n != 1 {
		t.Errorf("input accepted while draining: scanned %d", n)
	}
	close(f.ch("9780441013593"))
	if _, cmd := settle(t, m, e); !isQuit(cmd) {
		t.Error("did not quit once the lookup finished")
	}
	if got := m.Summary(); got != "scanned 1 · found 1 · failed 0" {
		t.Errorf("Summary = %q", got)
	}
}

func TestSecondCtrlCCancels(t *testing.T) {
	m, _, e := newModel(t)
	m, _ = typeLine(t, m, "9780441013593")
	m, cmd := update(t, m, ctrlC)
	if isQuit(cmd) {
		t.Fatal("first Ctrl+C quit with a lookup pending")
	}
	m, _ = update(t, m, tea.InterruptMsg{}) // a second interrupt, as SIGINT
	m, cmd = settle(t, m, e)
	if !isQuit(cmd) {
		t.Error("did not quit after cancelling")
	}
	if got := m.render(); !strings.Contains(got, "✗ 9780441013593  cancelled") {
		t.Errorf("view:\n%s", got)
	}
	if got := m.Summary(); got != "scanned 1 · found 0 · failed 1" {
		t.Errorf("Summary = %q", got)
	}
}

func TestNarrowAndShortTerminal(t *testing.T) {
	m, f, e := newModel(t)
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 40, Height: 10})
	for i := range 50 {
		m, _ = typeLine(t, m, "97804410135"+strconv.Itoa(10+i))
	}
	for i := range 49 {
		close(f.ch("97804410135" + strconv.Itoa(10+i)))
	}
	deadline := time.Now().Add(2 * time.Second)
	for e.Pending() > 1 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	m, _ = update(t, m, updateMsg{})
	lines := strings.Split(m.render(), "\n")
	rows := lines[1 : len(lines)-1]
	if len(rows) != 7 {
		t.Errorf("%d rows shown at height 10, want 7", len(rows))
	}
	if !strings.Contains(rows[len(rows)-1], "9780441013559") || !strings.Contains(rows[len(rows)-1], "waiting") {
		t.Errorf("last row %q, want the latest scan, waiting", rows[len(rows)-1])
	}
	for _, l := range lines[:len(lines)-1] {
		if n := utf8.RuneCountInString(stripANSI(l)); n > 40 {
			t.Errorf("line is %d runes wide: %q", n, l)
		}
	}
}

// stripANSI removes SGR escape sequences.
func stripANSI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == 0x1b {
			for i < len(s) && s[i] != 'm' {
				i++
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

package tui

import (
	"context"
	"errors"
	"image"
	"image/color"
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
	return New(e, 8080, Options{}), f, e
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

// Covers (spec 006).

// coverLookup answers at once: code "123" is invalid, codes ending in 000 have no cover link,
// every other code is a book whose cover is at https://covers.test/<code>.
func coverLookup(_ context.Context, code string) scan.Result {
	if code == "123" {
		return scan.Result{Code: code, Failure: &scan.Failure{Reason: scan.Invalid}}
	}
	link := "https://covers.test/" + code
	if strings.HasSuffix(code, "000") {
		link = ""
	}
	return scan.Result{Code: code, Book: &client.Book{Title: "Dune", Authors: []string{"Frank Herbert"}, LookupCount: 1, Source: client.Catalog, CoverUrl: link}}
}

// fetcher is a fake cover download: each link waits until released, and links containing
// "broken" fail.
type fetcher struct {
	mu      sync.Mutex
	calls   []string
	release map[string]chan struct{}
	stopped chan string // links whose download saw its context end
}

func newFetcher() *fetcher {
	return &fetcher{release: map[string]chan struct{}{}, stopped: make(chan string, 16)}
}

func (f *fetcher) ch(link string) chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.release[link]
	if !ok {
		c = make(chan struct{})
		f.release[link] = c
	}
	return c
}

func (f *fetcher) fetch(ctx context.Context, link string) (image.Image, error) {
	f.mu.Lock()
	f.calls = append(f.calls, link)
	f.mu.Unlock()
	select {
	case <-f.ch(link):
	case <-ctx.Done():
		f.stopped <- link
		return nil, ctx.Err()
	}
	if strings.Contains(link, "broken") {
		return nil, errors.New("broken cover")
	}
	img := image.NewRGBA(image.Rect(0, 0, 2, 3))
	img.Set(0, 0, color.White)
	return img, nil
}

func (f *fetcher) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func newCoverModel(t *testing.T, opts Options) (Model, *fetcher, *session.Engine) {
	t.Helper()
	f := newFetcher()
	if opts.Fetch == nil {
		opts.Fetch = f.fetch
	}
	e := session.New(context.Background(), coverLookup)
	t.Cleanup(func() { e.Cancel(); e.Wait() })
	m := New(e, 8080, opts)
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	return m, f, e
}

func kitty(t *testing.T, m Model) Model {
	t.Helper()
	m, _ = update(t, m, tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty})
	return m
}

// scanBook types code and delivers the finished lookup. It runs the returned commands in the
// background and returns the cover messages they produce, and whether a download started.
func scanBook(t *testing.T, m Model, e *session.Engine, f *fetcher, code string) (Model, <-chan tea.Msg, bool) {
	t.Helper()
	before := f.callCount()
	m, _ = typeLine(t, m, code)
	m, cmd := settle(t, m, e)
	msgs := runCmds(cmd)
	return m, msgs, waitCalls(f, before+1)
}

// runCmds runs cmd and every command of a batch in goroutines, and forwards the cover
// messages. Other commands, such as the wait for lookups, may block; their results are dropped.
func runCmds(cmd tea.Cmd) <-chan tea.Msg {
	out := make(chan tea.Msg, 8)
	var run func(c tea.Cmd)
	run = func(c tea.Cmd) {
		if c == nil {
			return
		}
		go func() {
			switch msg := c().(type) {
			case tea.BatchMsg:
				for _, sub := range msg {
					run(sub)
				}
			case coverMsg:
				out <- msg
			}
		}()
	}
	run(cmd)
	return out
}

// waitCalls reports whether the fetcher reaches n downloads within 200 ms.
func waitCalls(f *fetcher, n int) bool {
	deadline := time.Now().Add(200 * time.Millisecond)
	for time.Now().Before(deadline) {
		if f.callCount() >= n {
			return true
		}
		time.Sleep(2 * time.Millisecond)
	}
	return false
}

func TestCoversDetection(t *testing.T) {
	tests := []struct {
		name     string
		mode     CoverMode
		noColor  bool
		protocol tea.ImageProtocol
		wants    bool // asks the terminal
		enabled  bool
	}{
		{"auto kitty", CoversAuto, false, tea.ImageProtocolKitty, true, true},
		{"auto iterm2", CoversAuto, false, tea.ImageProtocolITerm2, true, true},
		{"auto sixel", CoversAuto, false, tea.ImageProtocolSixel, true, true},
		{"auto half-blocks", CoversAuto, false, tea.ImageProtocolHalfBlocks, true, false},
		{"auto NO_COLOR", CoversAuto, true, tea.ImageProtocolKitty, false, false},
		{"on NO_COLOR sixel", CoversOn, true, tea.ImageProtocolSixel, true, true},
		{"on half-blocks", CoversOn, false, tea.ImageProtocolHalfBlocks, true, false},
		{"off kitty", CoversOff, false, tea.ImageProtocolKitty, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _, _ := newCoverModel(t, Options{Covers: tt.mode, NoColor: tt.noColor})
			if got := m.wantsImages(); got != tt.wants {
				t.Errorf("wantsImages = %v, want %v", got, tt.wants)
			}
			m, _ = update(t, m, tea.ImageSupportMsg{Protocol: tt.protocol})
			if m.enabled != tt.enabled {
				t.Errorf("enabled = %v, want %v", m.enabled, tt.enabled)
			}
		})
	}
	t.Run("no fetcher", func(t *testing.T) {
		m, _, _ := newModel(t)
		if m.wantsImages() {
			t.Error("covers wanted without a fetcher")
		}
	})
}

func TestCoverShownForLatestBook(t *testing.T) {
	m, f, e := newCoverModel(t, Options{})
	if got := m.render(); strings.Contains(got, "loading cover") {
		t.Fatalf("area shown before covers are on:\n%s", got)
	}
	m = kitty(t, m)
	m, msgs, started := scanBook(t, m, e, f, "9780441013593")
	if !started {
		t.Fatal("no cover download started")
	}
	if got := m.render(); !strings.Contains(got, "loading cover…") {
		t.Errorf("no loading text:\n%s", got)
	}
	if imgs := m.View().Images; len(imgs) != 0 {
		t.Errorf("%d images while loading", len(imgs))
	}
	close(f.ch("https://covers.test/9780441013593"))
	m, _ = update(t, m, <-msgs)
	imgs := m.View().Images
	if len(imgs) != 1 {
		t.Fatalf("%d images, want 1", len(imgs))
	}
	want := tea.Image{Key: "https://covers.test/9780441013593", X: 82, Y: 1, Width: 18, Height: 12}
	got := imgs[0]
	if got.Key != want.Key || got.X != want.X || got.Y != want.Y || got.Width != want.Width || got.Height != want.Height || got.Image == nil {
		t.Errorf("image = %+v, want %+v", got, want)
	}
	if r := m.render(); strings.Contains(r, "loading cover") || strings.Contains(r, "no cover") {
		t.Errorf("text left under the cover:\n%s", r)
	}
	for i, l := range strings.Split(m.render(), "\n") {
		if n := utf8.RuneCountInString(strings.TrimRight(stripANSI(l), " ")); i > 0 && n > 81 {
			t.Errorf("line %d is %d wide, want at most 81 beside the cover: %q", i, n, l)
		}
	}

	// A failed lookup keeps the cover (US1 scenario 3).
	m, _, started = scanBook(t, m, e, f, "123")
	if started || len(m.View().Images) != 1 || m.View().Images[0].Key != want.Key {
		t.Error("failed lookup changed the cover")
	}

	// The same link again is a cache hit: shown at once, no download (FR-007).
	m, _, started = scanBook(t, m, e, f, "9780441013593")
	if started || f.callCount() != 1 {
		t.Errorf("cover downloaded again (%d downloads)", f.callCount())
	}
	if imgs := m.View().Images; len(imgs) != 1 || imgs[0].Key != want.Key {
		t.Error("cached cover not shown")
	}
}

func TestLateCoverIgnored(t *testing.T) {
	m, f, e := newCoverModel(t, Options{})
	m = kitty(t, m)
	m, first, ok1 := scanBook(t, m, e, f, "9780441013593")
	m, second, ok2 := scanBook(t, m, e, f, "9780141036144")
	if !ok1 || !ok2 {
		t.Fatal("downloads not started")
	}
	if got := m.render(); !strings.Contains(got, "loading cover…") {
		t.Fatalf("new book does not show loading:\n%s", got)
	}
	close(f.ch("https://covers.test/9780441013593"))
	m, _ = update(t, m, <-first)
	if imgs := m.View().Images; len(imgs) != 0 {
		t.Fatalf("earlier book's cover shown beside the latest: %+v", imgs)
	}
	if got := m.render(); !strings.Contains(got, "loading cover…") {
		t.Errorf("late cover replaced loading:\n%s", got)
	}
	close(f.ch("https://covers.test/9780141036144"))
	m, _ = update(t, m, <-second)
	if imgs := m.View().Images; len(imgs) != 1 || imgs[0].Key != "https://covers.test/9780141036144" {
		t.Errorf("latest cover not shown: %+v", imgs)
	}
}

func TestNoCover(t *testing.T) {
	m, f, e := newCoverModel(t, Options{})
	m = kitty(t, m)
	m, _, started := scanBook(t, m, e, f, "9780441013000") // no cover link
	if started || f.callCount() != 0 {
		t.Error("download started without a link")
	}
	if got := m.render(); !strings.Contains(got, "no cover") {
		t.Errorf("no 'no cover':\n%s", got)
	}

	m2, f2, e2 := newCoverModel(t, Options{})
	m2 = kitty(t, m2)
	m2, _, _ = scanBook(t, m2, e2, f2, "9780441013593")
	// The download fails.
	m2, _ = update(t, m2, coverMsg{index: m2.latest, link: "https://covers.test/9780441013593", err: errors.New("boom")})
	if got := m2.render(); !strings.Contains(got, "no cover") || len(m2.View().Images) != 0 {
		t.Errorf("failed download does not show 'no cover':\n%s", got)
	}
	// A failure is not cached: scanning the book again downloads it again.
	_, _, started = scanBook(t, m2, e2, f2, "9780441013593")
	if !started {
		t.Error("failed cover not retried")
	}
}

func TestCoversOffStartNothing(t *testing.T) {
	for _, tt := range []struct {
		name     string
		opts     Options
		protocol tea.ImageProtocol
	}{
		{"off", Options{Covers: CoversOff}, tea.ImageProtocolKitty},
		{"auto NO_COLOR", Options{Covers: CoversAuto, NoColor: true}, tea.ImageProtocolKitty},
		{"half-blocks", Options{Covers: CoversOn}, tea.ImageProtocolHalfBlocks},
		{"no answer", Options{}, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, f, e := newCoverModel(t, tt.opts)
			if tt.protocol != 0 {
				m, _ = update(t, m, tea.ImageSupportMsg{Protocol: tt.protocol})
			}
			m, _, started := scanBook(t, m, e, f, "9780441013593")
			if started || f.callCount() != 0 {
				t.Error("cover download started")
			}
			if len(m.View().Images) != 0 {
				t.Error("image in the view")
			}
			got := m.render()
			if strings.Contains(got, "cover") {
				t.Errorf("cover area drawn:\n%s", got)
			}
			if lines := strings.Split(got, "\n"); len(lines) != 3 {
				t.Errorf("%d lines, want header, row and prompt as in spec 003:\n%s", len(lines), got)
			}
		})
	}
}

func TestCoverAreaNeedsRoom(t *testing.T) {
	for _, tt := range []struct {
		w, h  int
		shown bool
	}{{79, 30, false}, {100, 17, false}, {80, 18, true}} {
		t.Run(strconv.Itoa(tt.w)+"x"+strconv.Itoa(tt.h), func(t *testing.T) {
			m, f, e := newCoverModel(t, Options{})
			m = kitty(t, m)
			m, msgs, _ := scanBook(t, m, e, f, "9780441013593")
			close(f.ch("https://covers.test/9780441013593"))
			m, _ = update(t, m, <-msgs)
			m, _ = update(t, m, tea.WindowSizeMsg{Width: tt.w, Height: tt.h})
			if got := len(m.View().Images) == 1; got != tt.shown {
				t.Errorf("image shown = %v, want %v", got, tt.shown)
			}
			if !tt.shown {
				lines := strings.Split(m.render(), "\n")
				if len(lines) != 3 {
					t.Errorf("%d lines without the area, want 3", len(lines))
				}
			}
		})
	}
}

func TestQuitEndsDownloadsAndDropsCover(t *testing.T) {
	m, f, e := newCoverModel(t, Options{})
	m = kitty(t, m)
	m, _, started := scanBook(t, m, e, f, "9780441013593")
	if !started {
		t.Fatal("no download")
	}
	m, cmd := typeLine(t, m, "q")
	if !isQuit(cmd) {
		t.Fatal("did not quit")
	}
	select {
	case link := <-f.stopped:
		if link != "https://covers.test/9780441013593" {
			t.Errorf("stopped %q", link)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("download not stopped on quit")
	}
	if len(m.View().Images) != 0 {
		t.Error("cover in the final frame")
	}
	if got := m.render(); strings.Contains(got, "cover") || len(strings.Split(got, "\n")) != 3 {
		t.Errorf("final frame differs from spec 003:\n%s", got)
	}
}

// Package tui is mimir-cli's interactive session: a Bubble Tea program that keeps taking scans
// while earlier lookups wait, and shows the results in scan order (spec 003 US1, FR-014).
package tui

import (
	"context"
	"fmt"
	"image"
	"net/url"
	"strings"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/ph/cetautomatix/cmd/mimir-cli/internal/cover"
	"github.com/ph/cetautomatix/cmd/mimir-cli/internal/scan"
	"github.com/ph/cetautomatix/cmd/mimir-cli/internal/session"
)

// updateMsg means one or more lookups finished.
type updateMsg struct{}

// CoverMode is the -covers setting (spec 006 FR-008).
type CoverMode int

const (
	CoversAuto CoverMode = iota // when the terminal reports a picture protocol and NO_COLOR is unset
	CoversOn                    // as auto, but also when NO_COLOR is set
	CoversOff                   // never
)

// Options configure covers. With a nil Fetch, covers stay off.
type Options struct {
	Covers  CoverMode
	NoColor bool // NO_COLOR is set and not empty
	Fetch   func(ctx context.Context, link string) (image.Image, error)
	Cache   *cover.Cache
}

// coverMsg carries a finished cover download for the entry with that index (research R6).
type coverMsg struct {
	index int
	link  string
	img   image.Image
	err   error
}

// coverArea is what the cover area shows for the latest found book.
type coverArea int

const (
	areaLoading coverArea = iota
	areaShown
	areaNone
)

// Cover area geometry (research R7).
const (
	areaWidth  = 18
	areaHeight = 12
	minWidth   = 80
	minHeight  = 18
)

// Model is the session's Bubble Tea model.
type Model struct {
	engine *session.Engine
	port   int
	input  textinput.Model
	spin   spinner.Model
	width  int
	height int

	draining  bool // input closed, waiting for lookups in progress
	cancelled bool // a second Ctrl+C cancelled them
	done      bool // quitting: draw the final frame without the cover area

	opts    Options
	ctx     context.Context // cancelled when the session quits, ending downloads
	cancel  context.CancelFunc
	enabled bool        // the terminal reported Kitty, iTerm2 or sixel, and the mode allows it
	latest  int         // index of the highest-numbered entry that is done and found; 0 for none
	shownAt int         // index the cover state below belongs to
	area    coverArea   // what the area shows for latest
	img     image.Image // latest's small copy when area == areaShown
	link    string      // latest's cover link, the image's key
}

// New returns a model that submits codes to engine; port is shown in failure messages.
func New(engine *session.Engine, port int, opts Options) Model {
	in := textinput.New()
	in.Prompt = prompt
	in.Placeholder = "scan or type a code, q to quit"
	in.Focus()
	if opts.Cache == nil {
		opts.Cache = cover.NewCache(100)
	}
	ctx, cancel := context.WithCancel(context.Background())
	return Model{
		engine: engine,
		port:   port,
		input:  in,
		spin:   spinner.New(spinner.WithSpinner(spinner.Dot)),
		opts:   opts,
		ctx:    ctx,
		cancel: cancel,
	}
}

// Init starts the spinner, the cursor blink and the wait for finished lookups, and asks the
// terminal how it draws pictures when covers may be shown.
func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.spin.Tick, textinput.Blink, m.waitForUpdate()}
	if m.wantsImages() {
		cmds = append(cmds, tea.RequestImageSupport)
	}
	return tea.Batch(cmds...)
}

// wantsImages reports whether the cover mode allows covers at all (spec 006 FR-001, FR-008).
func (m Model) wantsImages() bool {
	if m.opts.Fetch == nil {
		return false
	}
	switch m.opts.Covers {
	case CoversOn:
		return true
	case CoversAuto:
		return !m.opts.NoColor
	default:
		return false
	}
}

// quit ends the session: downloads stop and the final frame drops the cover area.
func (m Model) quit() (tea.Model, tea.Cmd) {
	m.done = true
	m.cancel()
	return m, tea.Quit
}

func (m Model) waitForUpdate() tea.Cmd {
	updates := m.engine.Updates()
	return func() tea.Msg {
		<-updates
		return updateMsg{}
	}
}

// Update handles keys, finished lookups, the spinner and the window size.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c":
			return m.interrupt()
		case "ctrl+d":
			if m.input.Value() == "" {
				return m.drain()
			}
		case "enter":
			return m.submit()
		}
		if m.draining {
			return m, nil
		}
	case tea.InterruptMsg:
		return m.interrupt()
	case updateMsg:
		if m.draining && m.engine.Pending() == 0 {
			return m.quit()
		}
		var cmd tea.Cmd
		m, cmd = m.refreshLatest()
		return m, tea.Batch(m.waitForUpdate(), cmd)
	case tea.ImageSupportMsg:
		switch msg.Protocol {
		case tea.ImageProtocolKitty, tea.ImageProtocolITerm2, tea.ImageProtocolSixel:
			m.enabled = m.wantsImages()
		default:
			m.enabled = false // never half-blocks (spec 006 Out of Scope)
		}
		if m.enabled && m.latest > 0 && m.shownAt != m.latest {
			return m.startCover()
		}
		return m, nil
	case coverMsg:
		if msg.index != m.latest || msg.index != m.shownAt {
			return m, nil // a late cover for an earlier book (FR-002)
		}
		if msg.err != nil {
			m.area, m.img = areaNone, nil
			return m, nil
		}
		m.opts.Cache.Put(msg.link, msg.img)
		m.area, m.img = areaShown, msg.img
		return m, nil
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.input.SetWidth(max(msg.Width-len(prompt)-1, 1))
		return m, nil
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

// submit handles Enter: empty lines are ignored, q or quit drains, anything else is looked up.
func (m Model) submit() (tea.Model, tea.Cmd) {
	if m.draining {
		return m, nil
	}
	line := scan.Normalize(m.input.Value())
	m.input.Reset()
	switch {
	case line == "":
		return m, nil
	case strings.EqualFold(line, "q"), strings.EqualFold(line, "quit"):
		return m.drain()
	}
	m.engine.Submit(line)
	return m, nil
}

// interrupt handles Ctrl+C: the first drains, the second cancels what is still waiting.
func (m Model) interrupt() (tea.Model, tea.Cmd) {
	if !m.draining {
		return m.drain()
	}
	m.cancelled = true
	m.engine.Cancel()
	return m, nil // each cancelled lookup finishes and sends an update, which quits
}

// drain closes input and quits once nothing is waiting.
func (m Model) drain() (tea.Model, tea.Cmd) {
	m.draining = true
	m.engine.Quit()
	m.input.Blur()
	if m.engine.Pending() == 0 {
		return m.quit()
	}
	return m, nil
}

// refreshLatest moves latest to the highest-numbered found entry and starts its cover. A
// failed lookup never changes latest, so the current cover stays (spec 006 US1 scenario 3).
func (m Model) refreshLatest() (Model, tea.Cmd) {
	entries := m.engine.Entries()
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if e.Index <= m.latest {
			break
		}
		if e.Done && e.Result.Found() {
			m.latest = e.Index
			break
		}
	}
	if !m.enabled || m.latest == 0 || m.shownAt == m.latest {
		return m, nil
	}
	next, cmd := m.startCover()
	return next.(Model), cmd
}

// startCover shows latest's cover from the cache, or "loading cover…" and starts its
// download, or "no cover" when it has no usable link.
func (m Model) startCover() (tea.Model, tea.Cmd) {
	m.shownAt = m.latest
	m.img, m.link = nil, ""
	var link string
	for _, e := range m.engine.Entries() {
		if e.Index == m.latest && e.Result.Book != nil {
			link = e.Result.Book.CoverUrl
		}
	}
	if u, err := url.Parse(link); link == "" || err != nil || u.Scheme != "https" {
		m.area = areaNone
		return m, nil
	}
	m.link = link
	if img, ok := m.opts.Cache.Get(link); ok {
		m.area, m.img = areaShown, img
		return m, nil
	}
	m.area = areaLoading
	ctx, fetch, index := m.ctx, m.opts.Fetch, m.latest
	return m, func() tea.Msg {
		img, err := fetch(ctx, link)
		return coverMsg{index: index, link: link, img: img, err: err}
	}
}

// View draws the header, the most recent rows that fit, the input line and, when covers are
// on, the latest book's cover to the right of the rows.
func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	if m.areaVisible() && m.area == areaShown {
		v.Images = []tea.Image{{
			Image: m.img, Key: m.link,
			X: m.width - areaWidth, Y: 1, Width: areaWidth, Height: areaHeight,
		}}
	}
	return v
}

// coverLayout reports whether the screen is laid out for covers: rows narrowed and the view
// kept tall enough for the area, so the prompt doesn't jump when the first cover appears.
func (m Model) coverLayout() bool {
	return m.enabled && !m.done && m.width >= minWidth && m.height >= minHeight
}

// areaVisible reports whether the cover area is drawn: covers laid out and a book found.
func (m Model) areaVisible() bool {
	return m.coverLayout() && m.latest > 0
}

// rowWidth is the width rows are cut to.
func (m Model) rowWidth() int {
	if m.coverLayout() {
		return m.width - areaWidth - 1
	}
	return m.width
}

func (m Model) render() string {
	var b strings.Builder
	c := m.engine.Counts()
	header := scan.Summary(c.Scanned, c.Found, c.Failed)
	if waiting := c.Scanned - c.Found - c.Failed; m.draining && waiting > 0 {
		if m.cancelled {
			header += fmt.Sprintf(" · cancelling %d lookups…", waiting)
		} else {
			header += fmt.Sprintf(" · finishing %d lookups… (Ctrl+C to cancel)", waiting)
		}
	}
	b.WriteString(headerStyle.Render(scan.Fit(header, m.width)))
	b.WriteByte('\n')

	entries := m.engine.Entries()
	if m.height > 3 && len(entries) > m.height-3 {
		entries = entries[len(entries)-(m.height-3):]
	}
	rows := make([]string, 0, max(len(entries), areaHeight))
	for _, e := range entries {
		rows = append(rows, m.row(e))
	}
	if m.coverLayout() {
		for len(rows) < areaHeight {
			rows = append(rows, "")
		}
		left := m.rowWidth()
		for i := range areaHeight {
			pad := max(left-lipgloss.Width(rows[i]), 0)
			rows[i] += strings.Repeat(" ", pad+1) + m.areaLine(i)
		}
	}
	for _, r := range rows {
		b.WriteString(r)
		b.WriteByte('\n')
	}
	if !m.draining {
		b.WriteString(m.input.View())
	}
	return b.String()
}

func (m Model) row(e session.Entry) string {
	w := m.rowWidth()
	switch {
	case !e.Done:
		return waitingStyle.Render(scan.Fit(fmt.Sprintf("%s %s  waiting for mimir", strings.TrimSpace(m.spin.View()), e.Code), w))
	case e.Result.Found():
		return bookStyle.Render(scan.Row(e.Result, m.port, w))
	default:
		return failureStyle.Render(scan.Row(e.Result, m.port, w))
	}
}

// areaLine is line i of the cover area's text: the middle line says "loading cover…" or
// "no cover" while there is no picture to draw over it.
func (m Model) areaLine(i int) string {
	if !m.areaVisible() || m.area == areaShown || i != areaHeight/2-1 {
		return ""
	}
	text := "loading cover…"
	if m.area == areaNone {
		text = "no cover"
	}
	return waitingStyle.Render(lipgloss.PlaceHorizontal(areaWidth, lipgloss.Center, text))
}

// Summary is the closing count line, printed after the program ends.
func (m Model) Summary() string {
	c := m.engine.Counts()
	return scan.Summary(c.Scanned, c.Found, c.Failed)
}

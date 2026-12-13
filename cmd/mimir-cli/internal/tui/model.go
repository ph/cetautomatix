// Package tui is mimir-cli's interactive session: a Bubble Tea program that keeps taking scans
// while earlier lookups wait, and shows the results in scan order (spec 003 US1, FR-014).
package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/ph/cetautomatix/cmd/mimir-cli/internal/scan"
	"github.com/ph/cetautomatix/cmd/mimir-cli/internal/session"
)

// updateMsg means one or more lookups finished.
type updateMsg struct{}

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
}

// New returns a model that submits codes to engine; port is shown in failure messages.
func New(engine *session.Engine, port int) Model {
	in := textinput.New()
	in.Prompt = prompt
	in.Placeholder = "scan or type a code, q to quit"
	in.Focus()
	return Model{
		engine: engine,
		port:   port,
		input:  in,
		spin:   spinner.New(spinner.WithSpinner(spinner.Dot)),
	}
}

// Init starts the spinner, the cursor blink and the wait for finished lookups.
func (m Model) Init() tea.Cmd {
	return tea.Batch(m.spin.Tick, textinput.Blink, m.waitForUpdate())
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
			return m, tea.Quit
		}
		return m, m.waitForUpdate()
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
		return m, tea.Quit
	}
	return m, nil
}

// View draws the header, the most recent rows that fit, and the input line.
func (m Model) View() tea.View {
	return tea.NewView(m.render())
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
	for _, e := range entries {
		b.WriteString(m.row(e))
		b.WriteByte('\n')
	}
	if !m.draining {
		b.WriteString(m.input.View())
	}
	return b.String()
}

func (m Model) row(e session.Entry) string {
	switch {
	case !e.Done:
		return waitingStyle.Render(scan.Fit(fmt.Sprintf("%s %s  waiting for mimir", strings.TrimSpace(m.spin.View()), e.Code), m.width))
	case e.Result.Found():
		return bookStyle.Render(scan.Row(e.Result, m.port, m.width))
	default:
		return failureStyle.Render(scan.Row(e.Result, m.port, m.width))
	}
}

// Summary is the closing count line, printed after the program ends.
func (m Model) Summary() string {
	c := m.engine.Counts()
	return scan.Summary(c.Scanned, c.Found, c.Failed)
}

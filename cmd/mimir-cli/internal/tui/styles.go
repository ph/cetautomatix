package tui

import "charm.land/lipgloss/v2"

// Styles for the session (research R7). Bubble Tea's renderer drops colour the terminal can't
// show, or that NO_COLOR asks it not to; rows still start with ✓, ✗ or a spinner.
var (
	bookStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	failureStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	waitingStyle = lipgloss.NewStyle().Faint(true)
	headerStyle  = lipgloss.NewStyle().Bold(true)
)

// prompt is the input line's prompt.
const prompt = "› "

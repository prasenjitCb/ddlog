package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var (
	titleStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#7D56F4"))

	helpStyle = lipgloss.NewStyle().
		Foreground(lipgloss.Color("#626262")).
		Italic(true)
)

// View implements tea.Model
func (m Model) View() string {
	if !m.ready {
		return "Initializing interactive chat..."
	}

	var sections []string

	// Viewport with conversation
	sections = append(sections, m.viewport.View())

	// Input area - use terminal width if available, fallback to 80
	separatorWidth := m.width
	if separatorWidth == 0 {
		separatorWidth = 80
	}
	sections = append(sections, "\n"+strings.Repeat("─", separatorWidth))
	sections = append(sections, m.textarea.View())

	// Help text with focus indicator
	focusIndicator := ""
	if m.textarea.Focused() {
		focusIndicator = "[TYPING] "
	} else {
		focusIndicator = "[SCROLL MODE - Press ESC to type] "
	}
	help := helpStyle.Render(focusIndicator + "Commands: read <file> | check service:<name> | exit | Ctrl+C quit | ↑↓ PgUp/PgDn scroll")
	sections = append(sections, help)

	// Error display
	if m.err != nil {
		sections = append(sections, fmt.Sprintf("\nError: %v", m.err))
	}

	return strings.Join(sections, "\n")
}

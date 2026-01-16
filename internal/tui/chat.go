package tui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/yourusername/ddlog/internal/ai"
)

// LaunchInteractiveChat starts the interactive TUI
func LaunchInteractiveChat(
	initialAnalysis *ai.AgentResult,
	agent *ai.Agent,
	provider ai.Provider,
	context *ConversationContext,
) error {
	model := NewModel(initialAnalysis, agent, provider, context)

	// Don't use AltScreen so original analysis remains visible
	p := tea.NewProgram(model)

	_, err := p.Run()
	return err
}

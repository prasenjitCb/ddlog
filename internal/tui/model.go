package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/yourusername/ddlog/internal/ai"
)

// NewModel creates a new TUI model
func NewModel(
	initialAnalysis *ai.AgentResult,
	agent *ai.Agent,
	provider ai.Provider,
	context *ConversationContext,
) Model {
	// Create textarea for user input
	ta := textarea.New()
	ta.Placeholder = "Ask a follow-up question, or type 'exit' to quit..."
	ta.Focus()
	ta.CharLimit = 500
	ta.SetHeight(3)
	ta.ShowLineNumbers = false

	// Create viewport for conversation display
	// Use reasonable defaults, will be resized on first WindowSizeMsg
	vp := viewport.New(100, 20)
	vp.SetContent("\n--- Interactive Chat Started ---\nAsk questions, type 'read <file>' to analyze files, or 'exit' to quit.\n")

	return Model{
		viewport:   vp,
		textarea:   ta,
		context:    context,
		agent:      agent,
		provider:   provider,
		ready:      false,
		processing: false,
	}
}

// Init implements tea.Model
func (m Model) Init() tea.Cmd {
	return textarea.Blink
}

// formatInitialAnalysis formats agent result for display
func formatInitialAnalysis(result *ai.AgentResult) string {
	var sb strings.Builder

	sb.WriteString("=== Initial Analysis Complete ===\n\n")
	sb.WriteString(fmt.Sprintf("Total Steps: %d\n", result.TotalSteps))
	sb.WriteString(fmt.Sprintf("Duration: %s\n\n", result.AnalysisDuration))

	// Show steps
	sb.WriteString("Steps Performed:\n")
	for _, step := range result.Steps {
		sb.WriteString(fmt.Sprintf("  %d. %s - %s\n",
			step.StepNumber, step.Action, step.Description))
	}

	sb.WriteString("\n")

	// Show summary
	if result.FinalAnalysis != nil {
		sb.WriteString("Root Cause:\n")
		sb.WriteString(result.FinalAnalysis.Summary)
		sb.WriteString("\n\n")

		if result.FinalAnalysis.RootCause != nil {
			sb.WriteString(fmt.Sprintf("Confidence: %.0f%%\n",
				result.FinalAnalysis.RootCause.Confidence*100))
			sb.WriteString(result.FinalAnalysis.RootCause.Description)
			sb.WriteString("\n")
		}
	}

	sb.WriteString("\n--- Interactive Mode ---\n")
	sb.WriteString("Ask follow-up questions, request file analysis, or check other services.\n\n")

	return sb.String()
}

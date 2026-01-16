package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/yourusername/ddlog/internal/ai"
)

// Messages for async operations
type analysisCompleteMsg struct {
	response string
	err      error
}

// Update implements tea.Model
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var (
		cmd  tea.Cmd
		cmds []tea.Cmd
	)

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

		if !m.ready {
			// Initialize viewport with proper size
			m.viewport = viewport.New(msg.Width, msg.Height-5)
			m.viewport.SetContent(m.viewport.View())
			m.ready = true
		} else {
			m.viewport.Width = msg.Width
			m.viewport.Height = msg.Height - 5
		}

		m.textarea.SetWidth(msg.Width)

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit

		case "enter":
			if m.processing {
				return m, nil // Ignore while processing
			}

			userInput := m.textarea.Value()
			if strings.TrimSpace(userInput) == "" {
				return m, nil
			}

			// Check for exit command
			if strings.ToLower(strings.TrimSpace(userInput)) == "exit" {
				return m, tea.Quit
			}

			// Add user message to context
			m.context.Messages = append(m.context.Messages, ChatMessage{
				Role:      "user",
				Content:   userInput,
				Timestamp: time.Now(),
			})

			// Update viewport with user message
			m.updateViewport()

			// Clear textarea
			m.textarea.Reset()
			m.textarea.Blur()

			// Start processing
			m.processing = true
			return m, m.processUserInput(userInput)

		case "pgup", "pgdown", "up", "down":
			// Allow scrolling through viewport when not typing
			if !m.processing && !m.textarea.Focused() {
				m.viewport, cmd = m.viewport.Update(msg)
				cmds = append(cmds, cmd)
				return m, tea.Batch(cmds...)
			}
			// If textarea is focused, let it handle the keys
			if !m.processing {
				m.textarea, cmd = m.textarea.Update(msg)
				cmds = append(cmds, cmd)
			}

		case "esc":
			// Toggle between scrolling and typing mode
			if m.textarea.Focused() {
				m.textarea.Blur()
			} else if !m.processing {
				m.textarea.Focus()
				cmds = append(cmds, textarea.Blink)
			}
			return m, tea.Batch(cmds...)

		default:
			if !m.processing && m.textarea.Focused() {
				m.textarea, cmd = m.textarea.Update(msg)
				cmds = append(cmds, cmd)
			}
		}

	case analysisCompleteMsg:
		m.processing = false
		m.err = nil // Clear any previous errors

		if msg.err != nil {
			m.err = msg.err
			errorMsg := fmt.Sprintf("Error: %v", msg.err)
			m.context.Messages = append(m.context.Messages, ChatMessage{
				Role:      "assistant",
				Content:   errorMsg,
				Timestamp: time.Now(),
			})
		} else {
			m.context.Messages = append(m.context.Messages, ChatMessage{
				Role:      "assistant",
				Content:   msg.response,
				Timestamp: time.Now(),
			})
		}

		// Update viewport to show new message
		m.updateViewport()

		// Ensure textarea is focused and ready for input
		cmd = m.textarea.Focus()
		cmds = append(cmds, cmd, textarea.Blink)

		return m, tea.Batch(cmds...)
	}

	// Update viewport
	m.viewport, cmd = m.viewport.Update(msg)
	cmds = append(cmds, cmd)

	return m, tea.Batch(cmds...)
}

// processUserInput handles user input and sends to agent
func (m Model) processUserInput(input string) tea.Cmd {
	return func() tea.Msg {
		// Process (this will be synchronous in bubbletea cmd)
		response, err := m.handleUserQuery(input)

		return analysisCompleteMsg{response: response, err: err}
	}
}

// handleUserQuery processes different types of user queries
func (m *Model) handleUserQuery(input string) (string, error) {
	ctx := context.Background()

	// Parse special commands
	input = strings.TrimSpace(input)
	lowerInput := strings.ToLower(input)

	// Handle "read file" command
	if strings.HasPrefix(lowerInput, "read ") {
		filePath := strings.TrimPrefix(input, "read ")
		filePath = strings.TrimPrefix(filePath, "READ ")
		return m.handleReadFile(ctx, filePath)
	}

	// Handle "analyze more" command
	if strings.Contains(lowerInput, "analyze more") ||
		strings.Contains(lowerInput, "more logs") {
		return "Re-analyzing with more logs is not yet implemented. Use the --limit flag to analyze more logs from the start.", nil
	}

	// Handle "check service" command
	if strings.HasPrefix(lowerInput, "check service") {
		serviceName := extractServiceName(input)
		return m.handleCheckService(ctx, serviceName)
	}

	// Handle "show code" command
	if strings.HasPrefix(lowerInput, "show code") {
		return "Showing code from specific steps is not yet implemented.", nil
	}

	// Default: general follow-up question
	return m.handleFollowUpQuestion(ctx, input)
}

// handleReadFile reads a specific file and adds to context
func (m *Model) handleReadFile(ctx context.Context, filePath string) (string, error) {
	if m.agent == nil {
		return "", fmt.Errorf("agent not available")
	}

	// Use agent's read_full_file capability
	action := ai.AgentAction{
		Type:        "read_full_file",
		Description: fmt.Sprintf("Reading file: %s", filePath),
		Parameters: map[string]interface{}{
			"file": filePath,
		},
	}

	step, err := m.agent.ExecuteStep(ctx, len(m.context.AgentSteps)+1,
		action, m.context.AgentSteps)
	if err != nil {
		return "", err
	}

	m.context.AgentSteps = append(m.context.AgentSteps, step)

	// Store in files read
	if content, ok := step.Output["content"].(string); ok {
		m.context.FilesRead[filePath] = content

		// Truncate for display
		displayContent := content
		if len(displayContent) > 500 {
			displayContent = displayContent[:500] + "\n... (truncated, full file in context)"
		}

		return fmt.Sprintf("File read successfully: %s\n\n%s",
			filePath, displayContent), nil
	}

	if errMsg, ok := step.Output["error"].(string); ok {
		return "", fmt.Errorf("%s", errMsg)
	}

	return "Failed to read file", fmt.Errorf("no content in step output")
}

// handleFollowUpQuestion sends follow-up to Claude with full context
func (m *Model) handleFollowUpQuestion(ctx context.Context, question string) (string, error) {
	// Build comprehensive prompt with all context
	systemPrompt := ai.BuildInteractiveSystemPrompt()
	userPrompt := m.buildFollowUpPrompt(question)

	response, err := m.provider.CreateMessage(ctx, systemPrompt, userPrompt, 4096)
	if err != nil {
		return "", err
	}

	return ai.ExtractTextFromResponse(response), nil
}

// buildFollowUpPrompt builds a prompt with full conversation context
func (m *Model) buildFollowUpPrompt(question string) string {
	var sb strings.Builder

	sb.WriteString("# Conversation Context\n\n")

	// Include initial analysis
	sb.WriteString("## Initial Analysis\n")
	sb.WriteString(fmt.Sprintf("Analyzed %d logs\n", len(m.context.InitialLogs)))
	sb.WriteString(fmt.Sprintf("Query: %s\n\n", m.context.Query))

	// Include previous conversation
	if len(m.context.Messages) > 1 {
		sb.WriteString("## Previous Conversation\n")
		// Show last 5 messages for context
		startIdx := 0
		if len(m.context.Messages) > 5 {
			startIdx = len(m.context.Messages) - 5
			sb.WriteString("... (previous messages omitted)\n\n")
		}
		for i := startIdx; i < len(m.context.Messages); i++ {
			msg := m.context.Messages[i]
			sb.WriteString(fmt.Sprintf("[%s]: %s\n\n", msg.Role, msg.Content))
		}
	}

	// Include files read
	if len(m.context.FilesRead) > 0 {
		sb.WriteString("## Files Read in This Session\n")
		for path, content := range m.context.FilesRead {
			// Truncate very large files in prompt
			displayContent := content
			if len(displayContent) > 5000 {
				displayContent = displayContent[:5000] + "\n... (truncated)"
			}
			sb.WriteString(fmt.Sprintf("### %s\n```\n%s\n```\n\n", path, displayContent))
		}
	}

	// Include all agent steps
	if len(m.context.AgentSteps) > 0 {
		sb.WriteString("## All Investigation Steps\n")
		for _, step := range m.context.AgentSteps {
			sb.WriteString(fmt.Sprintf("Step %d: %s - %s\n", step.StepNumber, step.Action, step.Description))
		}
		sb.WriteString("\n")
	}

	// The actual question
	sb.WriteString("## User Question\n")
	sb.WriteString(question)
	sb.WriteString("\n")

	return sb.String()
}

// updateViewport updates the viewport content with all messages
func (m *Model) updateViewport() {
	var content string

	// Calculate available width for wrapping (viewport width minus some padding)
	wrapWidth := m.viewport.Width - 4
	if wrapWidth <= 0 {
		wrapWidth = 76 // fallback
	}

	// Just show the conversation, not the initial analysis (already visible above)
	if len(m.context.Messages) == 0 {
		content = "\n--- Interactive Chat Started ---\nAsk questions, type 'read <file>' to analyze files, or 'exit' to quit.\n"
	}

	// Append all messages with word wrapping
	for _, msg := range m.context.Messages {
		if msg.Role == "user" {
			// Wrap with consideration for prefix
			prefix := "> You: "
			wrappedLines := wrapTextWithPrefix(msg.Content, wrapWidth, prefix)
			content += "\n" + wrappedLines + "\n"
		} else {
			// Wrap with consideration for prefix
			prefix := "Assistant: "
			wrappedLines := wrapTextWithPrefix(msg.Content, wrapWidth, prefix)
			content += "\n" + wrappedLines + "\n"
		}
	}

	if m.processing {
		content += "\n[Processing...]\n"
	}

	m.viewport.SetContent(content)
	m.viewport.GotoBottom()
}

// Helper functions

func extractServiceName(input string) string {
	parts := strings.Fields(input)
	for i, part := range parts {
		if part == "service" && i+1 < len(parts) {
			return parts[i+1]
		}
		if strings.HasPrefix(part, "service:") {
			return strings.TrimPrefix(part, "service:")
		}
	}
	return ""
}

func (m *Model) handleCheckService(ctx context.Context, service string) (string, error) {
	if service == "" {
		return "Please specify a service name: check service:<name> or check service <name>", nil
	}

	// For now, just acknowledge - full implementation would need Datadog client
	return fmt.Sprintf("Checking service '%s' is not fully implemented yet. "+
		"To check other services, run a new analyze command with:\n"+
		"ddlog analyze --query \"service:%s status:error\" --from 1h", service, service), nil
}

// wrapText wraps text to fit within the specified width
func wrapText(text string, width int) string {
	if width <= 0 {
		width = 80 // fallback
	}

	var result strings.Builder
	lines := strings.Split(text, "\n")

	for _, line := range lines {
		if len(line) <= width {
			result.WriteString(line)
			result.WriteString("\n")
			continue
		}

		// Word wrap long lines
		words := strings.Fields(line)
		if len(words) == 0 {
			result.WriteString("\n")
			continue
		}

		currentLine := words[0]
		for _, word := range words[1:] {
			if len(currentLine)+1+len(word) <= width {
				currentLine += " " + word
			} else {
				result.WriteString(currentLine)
				result.WriteString("\n")
				currentLine = word
			}
		}
		if currentLine != "" {
			result.WriteString(currentLine)
			result.WriteString("\n")
		}
	}

	return result.String()
}

// wrapTextWithPrefix wraps text with a prefix on first line and proper indentation
func wrapTextWithPrefix(text string, width int, prefix string) string {
	if width <= 0 {
		width = 80 // fallback
	}

	var result strings.Builder
	lines := strings.Split(text, "\n")
	indent := strings.Repeat(" ", len(prefix))
	firstLine := true

	for _, line := range lines {
		// Calculate available width for this line
		availableWidth := width
		linePrefix := indent
		if firstLine {
			linePrefix = prefix
			firstLine = false
		}
		availableWidth -= len(linePrefix)

		if availableWidth <= 0 {
			availableWidth = width - 2 // minimal fallback
		}

		// If line fits, just add it
		if len(line) <= availableWidth {
			result.WriteString(linePrefix)
			result.WriteString(line)
			result.WriteString("\n")
			continue
		}

		// Word wrap long lines
		words := strings.Fields(line)
		if len(words) == 0 {
			result.WriteString(linePrefix)
			result.WriteString("\n")
			continue
		}

		currentLine := words[0]
		for _, word := range words[1:] {
			if len(currentLine)+1+len(word) <= availableWidth {
				currentLine += " " + word
			} else {
				result.WriteString(linePrefix)
				result.WriteString(currentLine)
				result.WriteString("\n")
				currentLine = word
				linePrefix = indent // Subsequent wrapped lines use indent
			}
		}
		if currentLine != "" {
			result.WriteString(linePrefix)
			result.WriteString(currentLine)
			result.WriteString("\n")
		}
	}

	return strings.TrimSuffix(result.String(), "\n")
}

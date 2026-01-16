package tui

import (
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	"github.com/yourusername/ddlog/internal/ai"
	"github.com/yourusername/ddlog/pkg/models"
)

// ChatMessage represents a message in the conversation
type ChatMessage struct {
	Role      string    // "user" or "assistant"
	Content   string
	Timestamp time.Time
}

// ConversationContext holds full conversation context
type ConversationContext struct {
	InitialLogs     []*models.LogEntry
	InitialAnalysis *ai.AgentResult
	Messages        []ChatMessage
	AgentSteps      []*ai.AgentStep
	FilesRead       map[string]string // Path -> Content
	CurrentLimit    int
	CodePath        string
	Query           string
}

// Model is the Bubbletea model for interactive chat
type Model struct {
	viewport    viewport.Model
	textarea    textarea.Model
	context     *ConversationContext
	agent       *ai.Agent
	provider    ai.Provider
	width       int
	height      int
	ready       bool
	processing  bool
	err         error
}

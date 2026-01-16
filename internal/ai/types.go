package ai

// Message represents a message in the Claude API
type Message struct {
	Role    string `json:"role"` // user or assistant
	Content string `json:"content"`
}

// AnalysisRequest represents a request to analyze logs with Claude
type AnalysisRequest struct {
	Messages    []Message `json:"messages"`
	Model       string    `json:"model"`
	MaxTokens   int       `json:"max_tokens"`
	Temperature float64   `json:"temperature,omitempty"`
	System      string    `json:"system,omitempty"`
}

// AnalysisResponse represents Claude's response
type AnalysisResponse struct {
	ID      string         `json:"id"`
	Type    string         `json:"type"`
	Role    string         `json:"role"`
	Content []ContentBlock `json:"content"`
	Model   string         `json:"model"`
	Usage   Usage          `json:"usage"`
}

// ContentBlock represents a content block in the response
type ContentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// Usage represents token usage information
type Usage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

// StreamEvent represents a streaming event from Claude
type StreamEvent struct {
	Type    string `json:"type"`
	Delta   *Delta `json:"delta,omitempty"`
	Message *AnalysisResponse `json:"message,omitempty"`
}

// Delta represents incremental content in streaming
type Delta struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// ErrorResponse represents an error from the Claude API
type ErrorResponse struct {
	Type  string      `json:"type"`
	Error ErrorDetail `json:"error"`
}

// ErrorDetail contains error details
type ErrorDetail struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

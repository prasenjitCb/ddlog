package ai

import (
	"context"
	"fmt"
	"time"

	"github.com/go-resty/resty/v2"
)

const (
	// ClaudeAPIURL is the base URL for the Claude API
	ClaudeAPIURL = "https://api.anthropic.com/v1"

	// APIVersion is the Anthropic API version
	APIVersion = "2023-06-01"
)

// Client handles communication with the Claude API
type Client struct {
	apiKey     string
	model      string
	httpClient *resty.Client
}

// NewClient creates a new Claude API client
func NewClient(apiKey, model string) (*Client, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("API key is required")
	}

	if model == "" {
		model = "claude-sonnet-4-5-20250929-v1:0"
	}

	client := resty.New().
		SetBaseURL(ClaudeAPIURL).
		SetHeader("x-api-key", apiKey).
		SetHeader("anthropic-version", APIVersion).
		SetHeader("content-type", "application/json").
		SetTimeout(120 * time.Second) // 2 minute timeout

	return &Client{
		apiKey:     apiKey,
		model:      model,
		httpClient: client,
	}, nil
}

// Analyze sends a request to Claude and returns the analysis
func (c *Client) Analyze(ctx context.Context, req *AnalysisRequest) (*AnalysisResponse, error) {
	// Set defaults
	if req.Model == "" {
		req.Model = c.model
	}
	if req.MaxTokens == 0 {
		req.MaxTokens = 4096
	}
	if req.Temperature == 0 {
		req.Temperature = 1.0
	}

	var response AnalysisResponse
	var errorResp ErrorResponse

	resp, err := c.httpClient.R().
		SetContext(ctx).
		SetBody(req).
		SetResult(&response).
		SetError(&errorResp).
		Post("/messages")

	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}

	if resp.IsError() {
		return nil, fmt.Errorf("API error (%d): %s - %s",
			resp.StatusCode(),
			errorResp.Error.Type,
			errorResp.Error.Message)
	}

	return &response, nil
}

// Stream sends a request to Claude and streams the response
func (c *Client) Stream(ctx context.Context, req *AnalysisRequest) (<-chan StreamEvent, error) {
	// Set defaults
	if req.Model == "" {
		req.Model = c.model
	}
	if req.MaxTokens == 0 {
		req.MaxTokens = 4096
	}

	// Note: Streaming implementation would require SSE (Server-Sent Events) handling
	// For simplicity, we'll return a channel with a single event containing the full response
	eventChan := make(chan StreamEvent, 1)

	go func() {
		defer close(eventChan)

		response, err := c.Analyze(ctx, req)
		if err != nil {
			return
		}

		// Send the complete message as a single event
		eventChan <- StreamEvent{
			Type:    "message",
			Message: response,
		}
	}()

	return eventChan, nil
}

// SetBaseURL sets the base URL for the API client (useful for testing)
func (c *Client) SetBaseURL(url string) {
	c.httpClient.SetBaseURL(url)
}

// CreateMessage is a convenience method to create a single-turn analysis
func (c *Client) CreateMessage(ctx context.Context, systemPrompt, userPrompt string, maxTokens int) (*AnalysisResponse, error) {
	req := &AnalysisRequest{
		Model:     c.model,
		MaxTokens: maxTokens,
		System:    systemPrompt,
		Messages: []Message{
			{
				Role:    "user",
				Content: userPrompt,
			},
		},
	}

	return c.Analyze(ctx, req)
}

// ExtractTextFromResponse extracts the text content from a response
func ExtractTextFromResponse(response *AnalysisResponse) string {
	if response == nil || len(response.Content) == 0 {
		return ""
	}

	text := ""
	for _, block := range response.Content {
		if block.Type == "text" {
			text += block.Text
		}
	}

	return text
}

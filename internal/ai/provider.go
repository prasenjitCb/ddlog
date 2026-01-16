package ai

import (
	"context"
	"fmt"
	"os"

	"github.com/yourusername/ddlog/internal/cost"
)

// Provider defines the interface for AI providers (Anthropic, Bedrock)
type Provider interface {
	CreateMessage(ctx context.Context, systemPrompt, userPrompt string, maxTokens int) (*AnalysisResponse, error)
}

// ProviderConfig holds configuration for creating an AI provider
type ProviderConfig struct {
	// Common
	Model string

	// Anthropic
	AnthropicAPIKey string

	// AWS Bedrock
	AWSProfile string
	AWSRegion  string
	UseBedrock bool
}

// NewProvider creates an AI provider based on configuration
func NewProvider(ctx context.Context, cfg ProviderConfig) (Provider, error) {
	// If Bedrock is explicitly enabled or no Anthropic key is provided, use Bedrock
	if cfg.UseBedrock || (cfg.AnthropicAPIKey == "" && isAWSConfigured()) {
		return newBedrockProvider(ctx, cfg)
	}

	// Default to Anthropic
	if cfg.AnthropicAPIKey == "" {
		return nil, fmt.Errorf("ANTHROPIC_API_KEY is required or configure AWS Bedrock")
	}

	return newAnthropicProvider(cfg)
}

// newAnthropicProvider creates an Anthropic API client
func newAnthropicProvider(cfg ProviderConfig) (Provider, error) {
	client, err := NewClient(cfg.AnthropicAPIKey, cfg.Model)
	if err != nil {
		return nil, fmt.Errorf("failed to create Anthropic client: %w", err)
	}
	return &anthropicProvider{client: client}, nil
}

// newBedrockProvider creates an AWS Bedrock client
func newBedrockProvider(ctx context.Context, cfg ProviderConfig) (Provider, error) {
	// Default region if not specified
	region := cfg.AWSRegion
	if region == "" {
		region = os.Getenv("AWS_REGION")
		if region == "" {
			region = "us-east-1"
		}
	}

	client, err := NewBedrockClient(ctx, cfg.AWSProfile, region, cfg.Model)
	if err != nil {
		return nil, fmt.Errorf("failed to create Bedrock client: %w", err)
	}
	return client, nil
}

// isAWSConfigured checks if AWS credentials are configured
func isAWSConfigured() bool {
	// Check for AWS credentials in environment
	if os.Getenv("AWS_PROFILE") != "" {
		return true
	}
	if os.Getenv("AWS_ACCESS_KEY_ID") != "" {
		return true
	}
	// Check for AWS SSO session
	if os.Getenv("AWS_SESSION_TOKEN") != "" {
		return true
	}
	return false
}

// anthropicProvider wraps the Anthropic client to implement Provider interface
type anthropicProvider struct {
	client *Client
}

// CreateMessage implements Provider interface for Anthropic
func (a *anthropicProvider) CreateMessage(ctx context.Context, systemPrompt, userPrompt string, maxTokens int) (*AnalysisResponse, error) {
	return a.client.CreateMessage(ctx, systemPrompt, userPrompt, maxTokens)
}

// TrackedProvider wraps a Provider to track costs
type TrackedProvider struct {
	Provider Provider
	Tracker  *cost.CostTracker
}

// CreateMessage implements Provider interface with cost tracking
func (tp *TrackedProvider) CreateMessage(ctx context.Context, systemPrompt, userPrompt string, maxTokens int) (*AnalysisResponse, error) {
	resp, err := tp.Provider.CreateMessage(ctx, systemPrompt, userPrompt, maxTokens)
	if err == nil && resp != nil {
		// Track usage
		tp.Tracker.TrackClaudeUsage(resp.Usage.InputTokens, resp.Usage.OutputTokens, resp.Model)
	}
	return resp, err
}

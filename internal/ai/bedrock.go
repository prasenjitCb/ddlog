package ai

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
)

// BedrockClient wraps AWS Bedrock Runtime client for Claude
type BedrockClient struct {
	client  *bedrockruntime.Client
	modelID string
}

// NewBedrockClient creates a new AWS Bedrock client
func NewBedrockClient(ctx context.Context, profile, region, modelID string) (*BedrockClient, error) {
	var cfg aws.Config
	var err error

	// Load AWS config with optional profile
	if profile != "" {
		cfg, err = config.LoadDefaultConfig(ctx,
			config.WithRegion(region),
			config.WithSharedConfigProfile(profile),
		)
	} else {
		cfg, err = config.LoadDefaultConfig(ctx,
			config.WithRegion(region),
		)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to load AWS config: %w", err)
	}

	// Create Bedrock Runtime client
	client := bedrockruntime.NewFromConfig(cfg)

	// Default to Claude Sonnet 4.5 if not specified
	if modelID == "" {
		modelID = "us.anthropic.claude-sonnet-4-5-v2:0"
	}

	return &BedrockClient{
		client:  client,
		modelID: modelID,
	}, nil
}

// CreateMessage sends a message to Claude via Bedrock
func (b *BedrockClient) CreateMessage(ctx context.Context, systemPrompt, userPrompt string, maxTokens int) (*AnalysisResponse, error) {
	// Build request body in Anthropic format
	requestBody := map[string]interface{}{
		"anthropic_version": "bedrock-2023-05-31",
		"max_tokens":        maxTokens,
		"messages": []map[string]string{
			{
				"role":    "user",
				"content": userPrompt,
			},
		},
	}

	// Add system prompt if provided
	if systemPrompt != "" {
		requestBody["system"] = systemPrompt
	}

	// Marshal request to JSON
	requestJSON, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Invoke model
	output, err := b.client.InvokeModel(ctx, &bedrockruntime.InvokeModelInput{
		ModelId:     aws.String(b.modelID),
		ContentType: aws.String("application/json"),
		Accept:      aws.String("application/json"),
		Body:        requestJSON,
	})

	if err != nil {
		return nil, fmt.Errorf("bedrock invocation failed: %w", err)
	}

	// Parse response
	var response map[string]interface{}
	if err := json.Unmarshal(output.Body, &response); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	// Extract content from response
	var content string
	if contentArray, ok := response["content"].([]interface{}); ok && len(contentArray) > 0 {
		if contentMap, ok := contentArray[0].(map[string]interface{}); ok {
			if text, ok := contentMap["text"].(string); ok {
				content = text
			}
		}
	}

	// Extract usage info
	var inputTokens, outputTokens int
	if usage, ok := response["usage"].(map[string]interface{}); ok {
		if input, ok := usage["input_tokens"].(float64); ok {
			inputTokens = int(input)
		}
		if output, ok := usage["output_tokens"].(float64); ok {
			outputTokens = int(output)
		}
	}

	// Build response
	analysisResp := &AnalysisResponse{
		ID:      getStringOrDefault(response, "id", ""),
		Model:   b.modelID,
		Role:    "assistant",
		Content: []ContentBlock{{Type: "text", Text: content}},
		Usage: Usage{
			InputTokens:  inputTokens,
			OutputTokens: outputTokens,
		},
	}

	return analysisResp, nil
}

// Helper to safely extract string from map
func getStringOrDefault(m map[string]interface{}, key, defaultValue string) string {
	if val, ok := m[key].(string); ok {
		return val
	}
	return defaultValue
}

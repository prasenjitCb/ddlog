package integration

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/yourusername/ddlog/internal/ai"
	"github.com/yourusername/ddlog/internal/correlator"
	"github.com/yourusername/ddlog/internal/datadog"
	"github.com/yourusername/ddlog/pkg/config"
	"github.com/yourusername/ddlog/pkg/models"
	"github.com/yourusername/ddlog/test/integration/testutil"
)

func TestAnalyzeCommand(t *testing.T) {
	// Setup mock servers
	mockDD := testutil.MockDatadogServer()
	defer mockDD.Close()

	mockClaude := testutil.MockAnthropicServer()
	defer mockClaude.Close()

	ctx := context.Background()

	t.Run("DirectAnalysis", func(t *testing.T) {
		// Create Datadog client
		cfg := &config.Config{
			Datadog: config.DatadogConfig{
				APIKey: "test-api-key",
				AppKey: "test-app-key",
				Site:   "datadoghq.com",
			},
		}

		ddClient, err := datadog.NewClient(cfg.Datadog.APIKey, cfg.Datadog.AppKey, cfg.Datadog.Site)
		if err != nil {
			t.Fatalf("Failed to create Datadog client: %v", err)
		}
		ddClient.SetHost(mockDD.URL)

		// Search for logs
		qb := datadog.NewQueryBuilder().
			WithQuery("status:error").
			WithLimit(10)

		req := qb.BuildRequest()
		resp, err := ddClient.SearchLogs(ctx, req)
		if err != nil {
			t.Fatalf("SearchLogs failed: %v", err)
		}

		if len(resp.Logs) == 0 {
			t.Fatal("No logs found for analysis")
		}

		// Create Anthropic client
		claudeClient, err := ai.NewClient("test-api-key", "claude-sonnet-4-5-20250929-v1:0")
		if err != nil {
			t.Fatalf("Failed to create Claude client: %v", err)
		}
		claudeClient.SetBaseURL(mockClaude.URL)

		// Build prompt
		systemPrompt := ai.SystemPromptRootCause
		userPrompt := ai.BuildRootCausePrompt(resp.Logs, nil, "")

		// Analyze with Claude
		response, err := claudeClient.CreateMessage(ctx, systemPrompt, userPrompt, 4096)
		if err != nil {
			t.Fatalf("Claude analysis failed: %v", err)
		}

		if response == nil {
			t.Fatal("Expected non-nil response")
		}

		// Extract text
		responseText := ai.ExtractTextFromResponse(response)
		if responseText == "" {
			t.Error("Expected non-empty response text")
		}

		// Verify response contains expected content
		if !strings.Contains(responseText, "database") {
			t.Error("Expected response to mention database issues")
		}
	})

	t.Run("StructuredAnalysis", func(t *testing.T) {
		// Create Anthropic client
		claudeClient, err := ai.NewClient("test-api-key", "claude-sonnet-4-5-20250929-v1:0")
		if err != nil {
			t.Fatalf("Failed to create Claude client: %v", err)
		}
		claudeClient.SetBaseURL(mockClaude.URL)

		// Create mock logs
		logs := []*models.LogEntry{
			{
				ID:      "log-1",
				Message: "Error connecting to database - root cause analysis needed",
				Status:  "error",
				Service: "api",
			},
		}

		// Build analysis prompt
		systemPrompt := ai.SystemPromptRootCause
		userPrompt := ai.BuildRootCausePrompt(logs, nil, "")

		// Get analysis
		response, err := claudeClient.CreateMessage(ctx, systemPrompt, userPrompt, 4096)
		if err != nil {
			t.Fatalf("Analysis failed: %v", err)
		}

		responseText := ai.ExtractTextFromResponse(response)

		// Parse structured response
		result, err := ai.ParseAnalysisResponse(responseText, response.Model)
		if err != nil {
			t.Fatalf("Failed to parse analysis response: %v", err)
		}

		// Validate analysis result
		if result.Summary == "" {
			t.Error("Expected non-empty summary")
		}

		if result.Severity == "" {
			t.Error("Expected severity to be set")
		}

		if result.RootCause == nil {
			t.Error("Expected root cause analysis")
		} else {
			if result.RootCause.Description == "" {
				t.Error("Expected root cause description")
			}

			if result.RootCause.Confidence == 0 {
				t.Error("Expected non-zero confidence")
			}

			if result.RootCause.Category == "" {
				t.Error("Expected root cause category")
			}
		}

		if len(result.Recommendations) == 0 {
			t.Error("Expected at least one recommendation")
		} else {
			rec := result.Recommendations[0]
			if rec.Title == "" {
				t.Error("Expected recommendation title")
			}

			if rec.Priority == "" {
				t.Error("Expected recommendation priority")
			}

			if len(rec.Steps) == 0 {
				t.Error("Expected recommendation steps")
			}

			if len(rec.CodeChanges) == 0 {
				t.Error("Expected code changes in recommendation")
			}
		}
	})

	t.Run("AnalysisWithCodeCorrelation", func(t *testing.T) {
		// Create temp code directory
		tmpDir, err := os.MkdirTemp("", "ddlog-code-*")
		if err != nil {
			t.Fatalf("Failed to create temp dir: %v", err)
		}
		defer os.RemoveAll(tmpDir)

		// Create sample code file
		codeFile := tmpDir + "/database.go"
		codeContent := `package main

import "database/sql"

func GetConnection() (*sql.DB, error) {
	conn := db.GetConnection()
	result := conn.Query(sql)
	return result, nil
}
`
		if err := os.WriteFile(codeFile, []byte(codeContent), 0644); err != nil {
			t.Fatalf("Failed to write code file: %v", err)
		}

		// Create log with error message that appears in code
		log := &models.LogEntry{
			ID:      "log-1",
			Message: "GetConnection failed",
			Status:  "error",
			Service: "api",
		}

		// Correlate with code
		corr := correlator.NewCorrelator(tmpDir)
		opts := correlator.CorrelationOptions{
			BasePath:       tmpDir,
			MaxMatches:     5,
			IncludeContext: true,
			ContextLines:   3,
		}

		correlation, err := corr.CorrelateLog(log, opts)
		if err != nil {
			t.Fatalf("Correlation failed: %v", err)
		}

		// Should find the GetConnection function
		if len(correlation.CodeMatches) == 0 {
			t.Error("Expected code matches from correlation")
		}

		// Create Claude client
		claudeClient, err := ai.NewClient("test-api-key", "claude-sonnet-4-5-20250929-v1:0")
		if err != nil {
			t.Fatalf("Failed to create Claude client: %v", err)
		}
		claudeClient.SetBaseURL(mockClaude.URL)

		// Build prompt with correlation
		systemPrompt := ai.SystemPromptRootCause
		userPrompt := ai.BuildRootCausePrompt([]*models.LogEntry{log}, correlation, "")

		// Analyze
		response, err := claudeClient.CreateMessage(ctx, systemPrompt, userPrompt, 4096)
		if err != nil {
			t.Fatalf("Analysis with correlation failed: %v", err)
		}

		responseText := ai.ExtractTextFromResponse(response)
		if responseText == "" {
			t.Error("Expected non-empty response")
		}

		// Verify correlation data was included
		if !strings.Contains(userPrompt, "GetConnection") {
			t.Error("Expected prompt to include correlated function name")
		}
	})

	t.Run("AgentMode", func(t *testing.T) {
		// Create temp code directory
		tmpDir, err := os.MkdirTemp("", "ddlog-agent-*")
		if err != nil {
			t.Fatalf("Failed to create temp dir: %v", err)
		}
		defer os.RemoveAll(tmpDir)

		// Create sample code
		codeFile := tmpDir + "/main.go"
		codeContent := `package main

func ProcessRequest() error {
	return fmt.Errorf("database connection failed")
}
`
		if err := os.WriteFile(codeFile, []byte(codeContent), 0644); err != nil {
			t.Fatalf("Failed to write code file: %v", err)
		}

		// Create Claude client
		claudeClient, err := ai.NewClient("test-api-key", "claude-sonnet-4-5-20250929-v1:0")
		if err != nil {
			t.Fatalf("Failed to create Claude client: %v", err)
		}
		claudeClient.SetBaseURL(mockClaude.URL)

		// Create agent
		agentConfig := ai.AgentConfig{
			CodePath: tmpDir,
			MaxSteps: 3,
			Verbose:  false,
		}

		agent := ai.NewAgent(claudeClient, agentConfig)

		// Create mock logs
		logs := []*models.LogEntry{
			{
				ID:      "log-1",
				Message: "database connection failed",
				Status:  "error",
				Service: "api",
			},
		}

		// Run agent analysis
		result, err := agent.RunAnalysis(ctx, logs, nil)
		if err != nil {
			t.Fatalf("Agent analysis failed: %v", err)
		}

		// Validate agent result
		if result.TotalSteps == 0 {
			t.Error("Expected agent to execute at least one step")
		}

		if len(result.Steps) == 0 {
			t.Error("Expected agent steps in result")
		}

		if result.FinalAnalysis == nil {
			t.Error("Expected final analysis from agent")
		}

		if result.AnalysisDuration == 0 {
			t.Error("Expected non-zero analysis duration")
		}

		// Verify first step
		firstStep := result.Steps[0]
		if firstStep.Action != "initial_analysis" {
			t.Errorf("Expected first step to be 'initial_analysis', got '%s'", firstStep.Action)
		}

		if firstStep.StepNumber != 1 {
			t.Errorf("Expected first step number to be 1, got %d", firstStep.StepNumber)
		}
	})

	t.Run("ProviderAbstraction", func(t *testing.T) {
		// Test that provider interface works correctly
		providerConfig := ai.ProviderConfig{
			Model:           "claude-sonnet-4-5-20250929-v1:0",
			AnthropicAPIKey: "test-api-key",
			UseBedrock:      false,
		}

		provider, err := ai.NewProvider(ctx, providerConfig)
		if err != nil {
			t.Fatalf("Failed to create provider: %v", err)
		}

		// For testing, we need to set the base URL
		if anthropicProvider, ok := provider.(*ai.Client); ok {
			anthropicProvider.SetBaseURL(mockClaude.URL)
		}

		// Test CreateMessage through provider interface
		response, err := provider.CreateMessage(ctx, "test system", "test user", 100)
		if err != nil {
			t.Fatalf("Provider CreateMessage failed: %v", err)
		}

		if response == nil {
			t.Error("Expected non-nil response from provider")
		}
	})
}

func TestPromptBuilding(t *testing.T) {
	t.Run("BasicRootCausePrompt", func(t *testing.T) {
		logs := []*models.LogEntry{
			{
				ID:      "log-1",
				Message: "Test error",
				Status:  "error",
				Service: "test-service",
			},
		}

		prompt := ai.BuildRootCausePrompt(logs, nil, "")

		// Verify prompt contains log information
		if !strings.Contains(prompt, "Test error") {
			t.Error("Prompt should contain log message")
		}

		if !strings.Contains(prompt, "test-service") {
			t.Error("Prompt should contain service name")
		}

		if !strings.Contains(prompt, "error") {
			t.Error("Prompt should contain status")
		}
	})

	t.Run("PromptWithCorrelation", func(t *testing.T) {
		logs := []*models.LogEntry{
			{
				ID:      "log-1",
				Message: "Database error",
				Status:  "error",
				Service: "api",
			},
		}

		correlation := &correlator.CorrelationResult{
			CodeMatches: []*correlator.CodeMatch{
				{
					FilePath:   "database.go",
					Line:       42,
					Function:   "Connect",
					Confidence: 0.95,
				},
			},
		}

		prompt := ai.BuildRootCausePrompt(logs, correlation, "")

		// Verify correlation information is included
		if !strings.Contains(prompt, "database.go") {
			t.Error("Prompt should contain correlated file")
		}

		if !strings.Contains(prompt, "Connect") {
			t.Error("Prompt should contain correlated function")
		}
	})

	t.Run("PromptWithCustomInstructions", func(t *testing.T) {
		logs := []*models.LogEntry{
			{
				ID:      "log-1",
				Message: "Memory leak detected",
				Status:  "warning",
				Service: "worker",
			},
		}

		customPrompt := "Focus on memory management issues"

		prompt := ai.BuildRootCausePrompt(logs, nil, customPrompt)

		// Verify custom instructions are included
		if !strings.Contains(prompt, customPrompt) {
			t.Error("Prompt should contain custom instructions")
		}
	})
}

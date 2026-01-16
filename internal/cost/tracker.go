package cost

import (
	"fmt"
	"strings"
	"sync"
)

// Claude model pricing per million tokens (as of Dec 2024)
const (
	ClaudeSonnet45InputPrice  = 3.00  // per million input tokens
	ClaudeSonnet45OutputPrice = 15.00 // per million output tokens
	Claude35SonnetInputPrice  = 3.00
	Claude35SonnetOutputPrice = 15.00
	ClaudeHaikuInputPrice     = 0.25
	ClaudeHaikuOutputPrice    = 1.25
	ClaudeOpusInputPrice      = 15.00
	ClaudeOpusOutputPrice     = 75.00
)

// ClaudeMetrics tracks Claude API usage
type ClaudeMetrics struct {
	TotalInputTokens  int
	TotalOutputTokens int
	TotalRequests     int
	EstimatedCost     float64
	ModelBreakdown    map[string]*ModelUsage
}

// ModelUsage tracks usage per model
type ModelUsage struct {
	InputTokens  int
	OutputTokens int
	Requests     int
	Cost         float64
}

// DatadogMetrics tracks Datadog API call counts
type DatadogMetrics struct {
	LogsAPIv2Calls    int
	APMTraceCalls     int
	MetricsAPICalls   int
	ServiceMapCalls   int
	TotalAPICalls     int
}

// AgentMetrics tracks agent operation statistics
type AgentMetrics struct {
	TotalSteps      int
	MaxDepth        int
	ActionsBreakdown map[string]int
}

// CostSummary provides comprehensive cost information
type CostSummary struct {
	ClaudeUsage     *ClaudeMetrics
	DatadogMetrics  *DatadogMetrics
	AgentMetrics    *AgentMetrics
}

// CostTracker tracks all costs during an analysis
type CostTracker struct {
	mu               sync.Mutex
	claudeMetrics    *ClaudeMetrics
	datadogMetrics   *DatadogMetrics
	agentMetrics     *AgentMetrics
}

// NewCostTracker creates a new cost tracker
func NewCostTracker() *CostTracker {
	return &CostTracker{
		claudeMetrics: &ClaudeMetrics{
			ModelBreakdown: make(map[string]*ModelUsage),
		},
		datadogMetrics: &DatadogMetrics{},
		agentMetrics: &AgentMetrics{
			ActionsBreakdown: make(map[string]int),
		},
	}
}

// TrackClaudeUsage tracks a Claude API call
func (t *CostTracker) TrackClaudeUsage(inputTokens, outputTokens int, model string) {
	t.mu.Lock()
	defer t.mu.Unlock()

	// Update totals
	t.claudeMetrics.TotalInputTokens += inputTokens
	t.claudeMetrics.TotalOutputTokens += outputTokens
	t.claudeMetrics.TotalRequests++

	// Calculate cost for this call
	cost := t.calculateModelCost(inputTokens, outputTokens, model)
	t.claudeMetrics.EstimatedCost += cost

	// Track per-model breakdown
	if _, exists := t.claudeMetrics.ModelBreakdown[model]; !exists {
		t.claudeMetrics.ModelBreakdown[model] = &ModelUsage{}
	}
	usage := t.claudeMetrics.ModelBreakdown[model]
	usage.InputTokens += inputTokens
	usage.OutputTokens += outputTokens
	usage.Requests++
	usage.Cost += cost
}

// calculateModelCost calculates cost based on model and token counts
func (t *CostTracker) calculateModelCost(inputTokens, outputTokens int, model string) float64 {
	var inputPrice, outputPrice float64

	// Determine pricing based on model
	modelLower := strings.ToLower(model)
	switch {
	case strings.Contains(modelLower, "sonnet-4-5") || strings.Contains(modelLower, "sonnet-4.5"):
		inputPrice = ClaudeSonnet45InputPrice
		outputPrice = ClaudeSonnet45OutputPrice
	case strings.Contains(modelLower, "3-5-sonnet") || strings.Contains(modelLower, "3.5-sonnet"):
		inputPrice = Claude35SonnetInputPrice
		outputPrice = Claude35SonnetOutputPrice
	case strings.Contains(modelLower, "haiku"):
		inputPrice = ClaudeHaikuInputPrice
		outputPrice = ClaudeHaikuOutputPrice
	case strings.Contains(modelLower, "opus"):
		inputPrice = ClaudeOpusInputPrice
		outputPrice = ClaudeOpusOutputPrice
	default:
		// Default to Sonnet 4.5 pricing
		inputPrice = ClaudeSonnet45InputPrice
		outputPrice = ClaudeSonnet45OutputPrice
	}

	// Calculate cost (prices are per million tokens)
	inputCost := (float64(inputTokens) / 1_000_000.0) * inputPrice
	outputCost := (float64(outputTokens) / 1_000_000.0) * outputPrice

	return inputCost + outputCost
}

// TrackDatadogCall tracks a Datadog API call
func (t *CostTracker) TrackDatadogCall(apiType string) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.datadogMetrics.TotalAPICalls++

	switch apiType {
	case "logs_v2":
		t.datadogMetrics.LogsAPIv2Calls++
	case "apm_traces":
		t.datadogMetrics.APMTraceCalls++
	case "metrics":
		t.datadogMetrics.MetricsAPICalls++
	case "service_map":
		t.datadogMetrics.ServiceMapCalls++
	}
}

// TrackAgentStep tracks an agent step
func (t *CostTracker) TrackAgentStep(actionType string) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.agentMetrics.TotalSteps++
	t.agentMetrics.ActionsBreakdown[actionType]++

	// Update max depth if current step count exceeds it
	if t.agentMetrics.TotalSteps > t.agentMetrics.MaxDepth {
		t.agentMetrics.MaxDepth = t.agentMetrics.TotalSteps
	}
}

// CalculateTotalCost returns a comprehensive cost summary
func (t *CostTracker) CalculateTotalCost() *CostSummary {
	t.mu.Lock()
	defer t.mu.Unlock()

	return &CostSummary{
		ClaudeUsage:    t.claudeMetrics,
		DatadogMetrics: t.datadogMetrics,
		AgentMetrics:   t.agentMetrics,
	}
}

// DisplaySummary returns a formatted string summary of costs
func (t *CostTracker) DisplaySummary() string {
	t.mu.Lock()
	defer t.mu.Unlock()

	var sb strings.Builder

	sb.WriteString("💰 Cost Summary\n")
	sb.WriteString(strings.Repeat("-", 80) + "\n\n")

	// Claude API costs
	sb.WriteString("🤖 Claude API:\n")
	sb.WriteString(fmt.Sprintf("  Input Tokens:   %d\n", t.claudeMetrics.TotalInputTokens))
	sb.WriteString(fmt.Sprintf("  Output Tokens:  %d\n", t.claudeMetrics.TotalOutputTokens))
	sb.WriteString(fmt.Sprintf("  Total Requests: %d\n", t.claudeMetrics.TotalRequests))
	sb.WriteString(fmt.Sprintf("  Estimated Cost: $%.4f\n", t.claudeMetrics.EstimatedCost))

	// Model breakdown if multiple models used
	if len(t.claudeMetrics.ModelBreakdown) > 1 {
		sb.WriteString("\n  Model Breakdown:\n")
		for model, usage := range t.claudeMetrics.ModelBreakdown {
			sb.WriteString(fmt.Sprintf("    %s: %d requests, $%.4f\n",
				model, usage.Requests, usage.Cost))
		}
	}

	// Datadog API calls
	sb.WriteString("\n📊 Datadog API Calls:\n")
	sb.WriteString(fmt.Sprintf("  Logs API v2:    %d calls\n", t.datadogMetrics.LogsAPIv2Calls))
	if t.datadogMetrics.APMTraceCalls > 0 {
		sb.WriteString(fmt.Sprintf("  APM Traces:     %d calls\n", t.datadogMetrics.APMTraceCalls))
	}
	if t.datadogMetrics.MetricsAPICalls > 0 {
		sb.WriteString(fmt.Sprintf("  Metrics API:    %d calls\n", t.datadogMetrics.MetricsAPICalls))
	}
	if t.datadogMetrics.ServiceMapCalls > 0 {
		sb.WriteString(fmt.Sprintf("  Service Map:    %d calls\n", t.datadogMetrics.ServiceMapCalls))
	}
	sb.WriteString(fmt.Sprintf("  Total API Calls: %d\n", t.datadogMetrics.TotalAPICalls))

	// Agent operations
	sb.WriteString("\n🔄 Agent Operations:\n")
	sb.WriteString(fmt.Sprintf("  Total Steps: %d (max depth: %d)\n",
		t.agentMetrics.TotalSteps, t.agentMetrics.MaxDepth))

	if len(t.agentMetrics.ActionsBreakdown) > 0 {
		sb.WriteString("  Actions Breakdown:\n")
		for action, count := range t.agentMetrics.ActionsBreakdown {
			sb.WriteString(fmt.Sprintf("    - %s: %d\n", action, count))
		}
	}

	return sb.String()
}

// GetClaudeMetrics returns Claude usage metrics
func (t *CostTracker) GetClaudeMetrics() *ClaudeMetrics {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.claudeMetrics
}

// GetDatadogMetrics returns Datadog API call metrics
func (t *CostTracker) GetDatadogMetrics() *DatadogMetrics {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.datadogMetrics
}

// GetAgentMetrics returns agent operation metrics
func (t *CostTracker) GetAgentMetrics() *AgentMetrics {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.agentMetrics
}

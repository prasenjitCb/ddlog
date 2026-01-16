package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yourusername/ddlog/internal/analyzer"
	"github.com/yourusername/ddlog/internal/correlator"
	"github.com/yourusername/ddlog/internal/cost"
	"github.com/yourusername/ddlog/internal/datadog"
	"github.com/yourusername/ddlog/internal/discovery"
	"github.com/yourusername/ddlog/internal/git"
	"github.com/yourusername/ddlog/pkg/models"
)

// Agent orchestrates multi-step autonomous analysis
type Agent struct {
	provider    Provider
	analyzer   *analyzer.CodeSearcher
	correlator *correlator.Correlator
	astAnalyzer *analyzer.ASTAnalyzer
	maxSteps   int
	verbose    bool

	// Deep mode components
	ddClient         *datadog.Client
	serviceDiscovery *discovery.ServiceDiscovery
	gitHistory       *git.HistoryAnalyzer
	costTracker      *cost.CostTracker
	deepMode         bool

	// Store logs for re-aggregation
	currentLogs []*models.LogEntry
}

// AgentConfig holds agent configuration
type AgentConfig struct {
	CodePath    string
	MaxSteps    int
	Verbose     bool

	// Deep mode fields
	DeepMode         bool
	DDClient         *datadog.Client
	ServiceDiscovery *discovery.ServiceDiscovery
	GitHistory       *git.HistoryAnalyzer
	CostTracker      *cost.CostTracker
}

// AgentStep represents a single step in the agent's analysis
type AgentStep struct {
	StepNumber  int                    `json:"step_number"`
	Action      string                 `json:"action"` // analyze, search_code, correlate, ast_analyze
	Description string                 `json:"description"`
	Input       map[string]interface{} `json:"input"`
	Output      map[string]interface{} `json:"output"`
	Timestamp   time.Time              `json:"timestamp"`
}

// AgentResult represents the complete agent analysis result
type AgentResult struct {
	Steps            []*AgentStep          `json:"steps"`
	FinalAnalysis    *models.AnalysisResult `json:"final_analysis"`
	TotalSteps       int                    `json:"total_steps"`
	AnalysisDuration time.Duration          `json:"analysis_duration"`
	CostSummary      *cost.CostSummary      `json:"cost_summary,omitempty"`
}

// NewAgent creates a new Claude agent
func NewAgent(provider Provider, config AgentConfig) *Agent {
	var codeAnalyzer *analyzer.CodeSearcher
	var corr *correlator.Correlator
	var astAnalyzer *analyzer.ASTAnalyzer

	if config.CodePath != "" {
		codeAnalyzer = analyzer.NewCodeSearcher(config.CodePath)
		corr = correlator.NewCorrelator(config.CodePath)
		astAnalyzer = analyzer.NewASTAnalyzer(config.CodePath)
	}

	if config.MaxSteps == 0 {
		if config.DeepMode {
			config.MaxSteps = 20 // Default for deep mode
		} else {
			config.MaxSteps = 5 // Default max steps
		}
	}

	return &Agent{
		provider:         provider,
		analyzer:         codeAnalyzer,
		correlator:       corr,
		astAnalyzer:      astAnalyzer,
		maxSteps:         config.MaxSteps,
		verbose:          config.Verbose,
		deepMode:         config.DeepMode,
		ddClient:         config.DDClient,
		serviceDiscovery: config.ServiceDiscovery,
		gitHistory:       config.GitHistory,
		costTracker:      config.CostTracker,
	}
}

// RunAnalysis performs autonomous multi-step analysis
func (a *Agent) RunAnalysis(ctx context.Context, logs []*models.LogEntry, correlation *correlator.CorrelationResult) (*AgentResult, error) {
	startTime := time.Now()

	// Store logs for potential re-aggregation during analysis
	a.currentLogs = logs

	result := &AgentResult{
		Steps: make([]*AgentStep, 0),
	}

	// Build initial context (includes aggregation summary)
	initialContext := a.buildInitialContext(logs, correlation)

	// Step 1: Initial Analysis
	step1 := &AgentStep{
		StepNumber:  1,
		Action:      "initial_analysis",
		Description: "Analyzing logs and initial code correlation",
		Input: map[string]interface{}{
			"logs_count":      len(logs),
			"has_correlation": correlation != nil,
		},
		Timestamp: time.Now(),
	}

	if a.verbose {
		fmt.Printf("Step 1: Initial Analysis...\n")
	}

	// Ask Claude for initial analysis and next steps
	systemPrompt := a.buildAgentSystemPrompt()
	userPrompt := a.buildInitialAnalysisPrompt(initialContext)

	response, err := a.provider.CreateMessage(ctx, systemPrompt, userPrompt, 4096)
	if err != nil {
		return nil, fmt.Errorf("step 1 failed: %w", err)
	}

	responseText := ExtractTextFromResponse(response)
	step1.Output = map[string]interface{}{
		"analysis": responseText,
	}
	result.Steps = append(result.Steps, step1)

	// Parse Claude's response for next actions
	agentPlan := a.parseAgentPlan(responseText)

	// Execute subsequent steps based on Claude's plan
	for stepNum := 2; stepNum <= a.maxSteps && len(agentPlan.Actions) > 0; stepNum++ {
		if stepNum-2 >= len(agentPlan.Actions) {
			break
		}

		action := agentPlan.Actions[stepNum-2]
		step, err := a.ExecuteStep(ctx, stepNum, action, result.Steps)
		if err != nil {
			if a.verbose {
				fmt.Printf("Step %d failed: %v\n", stepNum, err)
			}
			continue
		}

		result.Steps = append(result.Steps, step)

		// After each step, ask Claude to analyze the new information
		if stepNum < a.maxSteps {
			synthesisStep, err := a.synthesizeStep(ctx, stepNum+1, result.Steps)
			if err == nil {
				result.Steps = append(result.Steps, synthesisStep)
				stepNum++ // Account for synthesis step
			}
		}
	}

	// Final synthesis
	finalAnalysis, err := a.generateFinalAnalysis(ctx, result.Steps)
	if err != nil {
		return nil, fmt.Errorf("final synthesis failed: %w", err)
	}

	result.FinalAnalysis = finalAnalysis
	result.TotalSteps = len(result.Steps)
	result.AnalysisDuration = time.Since(startTime)

	return result, nil
}

// AgentPlan represents Claude's analysis plan
type AgentPlan struct {
	Actions []AgentAction `json:"actions"`
}

// AgentAction represents a planned action
type AgentAction struct {
	Type        string                 `json:"type"`
	Description string                 `json:"description"`
	Parameters  map[string]interface{} `json:"parameters"`
}

// buildAgentSystemPrompt creates the system prompt for agent mode
func (a *Agent) buildAgentSystemPrompt() string {
	if !a.deepMode {
		return `You are an autonomous software debugging agent. Your task is to perform multi-step analysis of application errors.

IMPORTANT: The initial context includes a Log Aggregation Summary with counts by service, status, and error patterns.
You MUST reference these counts when stating confidence levels. For example:
- "Based on 150 occurrences of this error pattern across 3 services..."
- "With 95% of the 200 logs showing this pattern..."
Never state high confidence without citing the aggregation data.

You have access to these capabilities:
1. search_code: Search the codebase for specific patterns or errors
2. analyze_function: Analyze a specific function using AST
3. trace_calls: Build a call graph to understand function relationships
4. correlate_error: Match error messages to code locations
5. read_full_file: Read complete contents of a file for full context
   Parameters: {"file": "path/to/file.go"}
6. aggregate_logs: Re-aggregate logs with optional filters
   Parameters: {"service": "optional-service", "status": "optional-status"}`
	}

	return `You are an autonomous software debugging agent with DEEP ANALYSIS capabilities. Your task is to perform comprehensive multi-step analysis of application errors across logs, APM, metrics, git history, and service dependencies.

CRITICAL - CONFIDENCE SCORING:
The initial context includes a Log Aggregation Summary with counts by service, status, and error patterns.
You MUST reference these counts when stating confidence levels. For example:
- "Based on 150 occurrences of this error pattern across 3 services..."
- "With 95% of the 200 logs showing this pattern..."
- "The dominant error (85% of logs) is..."
NEVER state high confidence without citing specific numbers from the aggregation data.

You have access to these capabilities:

CODE ANALYSIS:
1. search_code: Search the codebase for specific patterns or errors
2. analyze_function: Analyze a specific function using AST
3. trace_calls: Build a call graph to understand function relationships
4. correlate_error: Match error messages to code locations
5. read_full_file: Read complete contents of a file for full context
   Parameters: {"file": "path/to/file.go"}

LOG ANALYSIS:
6. aggregate_logs: Re-aggregate logs with optional filters to get updated counts
   Parameters: {"service": "optional-filter", "status": "optional-filter"}
   Use this to drill down into specific services or error types

DEEP MODE CAPABILITIES:
7. query_apm_traces: Query APM traces for request flows
   Parameters: {"service": "service-name", "query": "error:true"}
8. query_metrics: Query performance metrics and error rates
   Parameters: {"service": "service-name", "metric": "error.rate"}
9. check_service_health: Get current service health metrics
   Parameters: {"service": "service-name"}
10. analyze_git_history: Get recent commits to specific files
    Parameters: {"file": "path/to/file.go"}
11. discover_services: Discover service dependencies from code
    Parameters: {}
12. find_deployments: Find recent deployments and releases
    Parameters: {}
13. widen_log_search: Search broader time ranges
    Parameters: {"query": "service:* error", "hours_back": 6}
14. correlate_traces: Correlate APM traces with logs
    Parameters: {"service": "service-name"}
15. index_codebase: Build structural index of entire codebase
    Parameters: {} (automatically uses code path)

DEEP ANALYSIS STRATEGY:
1. FIRST: Review the Log Aggregation Summary to understand the scale and patterns
2. Identify the dominant error pattern(s) by count and percentage
3. If unfamiliar with codebase, use index_codebase to understand structure
4. Use aggregate_logs with filters to drill into specific services
5. Expand to related services using APM and service discovery
6. Check metrics for performance degradation or spikes
7. Correlate with recent deployments or code changes
8. Follow the error trail across services to find root cause
9. Be thorough - use up to 20 steps if needed

For each analysis:
1. Examine the provided logs and aggregation summary
2. Cite specific counts: "Seeing N errors of type X (Y% of total)"
3. Plan 2-3 specific investigative actions
4. Provide your reasoning for each action

Format your response as:
{
  "initial_findings": "What you've learned so far (cite log counts)",
  "hypothesis": "Your current theory about the root cause",
  "evidence_summary": {
    "total_logs": N,
    "dominant_pattern": "pattern description",
    "dominant_count": N,
    "services_affected": ["list"]
  },
  "next_actions": [
    {"type": "aggregate_logs", "description": "drill into specific service", "parameters": {"service": "api"}},
    {"type": "query_metrics", "description": "...", "parameters": {"service": "...", "metric": "..."}}
  ],
  "confidence": 0.0-1.0
}

Be specific and focused. Each action should help validate or refute your hypothesis.`
}

// buildInitialContext builds context from logs and correlation
func (a *Agent) buildInitialContext(logs []*models.LogEntry, correlation *correlator.CorrelationResult) string {
	var parts []string

	parts = append(parts, "# Initial Context\n")

	// IMPORTANT: Add aggregation summary FIRST so Claude sees the scale before individual logs
	agg := aggregateLogs(logs)
	parts = append(parts, formatAggregation(agg))

	// Add sample logs (not all, since we have aggregation)
	parts = append(parts, "\n## Sample Logs (showing first 5 of ", fmt.Sprintf("%d)\n", len(logs)))
	for i, log := range logs {
		if i >= 5 {
			break
		}
		parts = append(parts, fmt.Sprintf("- [%s] %s: %s\n", log.Status, log.Service, log.Message))
	}

	// Add correlation if available
	if correlation != nil && len(correlation.CodeMatches) > 0 {
		parts = append(parts, "\n## Code Correlation\n")
		for i, match := range correlation.CodeMatches {
			if i >= 3 {
				break
			}
			parts = append(parts, fmt.Sprintf("- %s:%d - %s\n", match.FilePath, match.Line, match.Function))
		}
	}

	return strings.Join(parts, "")
}

// buildInitialAnalysisPrompt creates the initial analysis prompt
func (a *Agent) buildInitialAnalysisPrompt(context string) string {
	return fmt.Sprintf(`%s

Analyze this initial information and plan your investigation. What do you need to examine next to understand the root cause?

Provide your response in the specified JSON format.`, context)
}

// parseAgentPlan parses Claude's response into an action plan
func (a *Agent) parseAgentPlan(responseText string) *AgentPlan {
	plan := &AgentPlan{
		Actions: make([]AgentAction, 0),
	}

	// Try to parse JSON
	jsonText := extractJSON(responseText)

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(jsonText), &parsed); err != nil {
		return plan
	}

	// Extract next_actions
	if actions, ok := parsed["next_actions"].([]interface{}); ok {
		for _, action := range actions {
			if actionMap, ok := action.(map[string]interface{}); ok {
				agentAction := AgentAction{
					Type:        getString(actionMap, "type"),
					Description: getString(actionMap, "description"),
					Parameters:  getMap(actionMap, "parameters"),
				}
				plan.Actions = append(plan.Actions, agentAction)
			}
		}
	}

	return plan
}

// ExecuteStep executes a single agent step (public for TUI)
func (a *Agent) ExecuteStep(ctx context.Context, stepNum int, action AgentAction, previousSteps []*AgentStep) (*AgentStep, error) {
	step := &AgentStep{
		StepNumber:  stepNum,
		Action:      action.Type,
		Description: action.Description,
		Input:       action.Parameters,
		Timestamp:   time.Now(),
		Output:      make(map[string]interface{}),
	}

	if a.verbose {
		fmt.Printf("Step %d: %s - %s\n", stepNum, action.Type, action.Description)
	}

	switch action.Type {
	case "search_code":
		pattern := getString(action.Parameters, "pattern")
		if pattern != "" && a.analyzer != nil {
			matches, err := a.analyzer.SearchPattern(pattern)
			if err == nil {
				step.Output["matches_count"] = len(matches)
				step.Output["matches"] = matches[:min(len(matches), 5)] // First 5

				// Auto-read full files for top 3 matches
				filesRead := make(map[string]string)
				for i := 0; i < min(len(matches), 3); i++ {
					if _, exists := filesRead[matches[i].File]; !exists {
						if content, err := a.readFullFile(matches[i].File); err == nil {
							filesRead[matches[i].File] = content
						}
					}
				}
				if len(filesRead) > 0 {
					step.Output["full_files"] = filesRead
				}
			}
		}

	case "read_full_file":
		filePath := getString(action.Parameters, "file")
		if filePath != "" {
			content, err := a.readFullFile(filePath)
			if err == nil {
				step.Output["file_path"] = filePath
				step.Output["content"] = content
				step.Output["size_bytes"] = len(content)
			} else {
				step.Output["error"] = err.Error()
			}
		}

	case "analyze_function":
		file := getString(action.Parameters, "file")
		function := getString(action.Parameters, "function")
		if file != "" && function != "" && a.astAnalyzer != nil {
			funcInfo, err := a.astAnalyzer.AnalyzeFunction(file, function)
			if err == nil {
				step.Output["function_info"] = funcInfo
			}
		}

	case "trace_calls":
		entryPoint := getString(action.Parameters, "entry_point")
		depth := 3
		if d, ok := action.Parameters["depth"].(float64); ok {
			depth = int(d)
		}
		if entryPoint != "" && a.astAnalyzer != nil {
			callGraph, err := a.astAnalyzer.GetCallGraph(entryPoint, depth)
			if err == nil {
				step.Output["call_graph"] = callGraph
			}
		}

	case "correlate_error":
		errorMsg := getString(action.Parameters, "error_message")
		if errorMsg != "" && a.analyzer != nil {
			matches, err := a.analyzer.SearchError(errorMsg)
			if err == nil {
				step.Output["error_matches"] = matches[:min(len(matches), 5)]
			}
		}

	// Deep mode actions
	case "query_apm_traces":
		if a.deepMode && a.ddClient != nil {
			service := getString(action.Parameters, "service")
			query := getString(action.Parameters, "query")
			if service != "" {
				req := &datadog.TraceSearchRequest{
					Query:    query,
					Services: []string{service},
					From:     time.Now().Add(-1 * time.Hour),
					To:       time.Now(),
					Limit:    10,
				}
				traces, err := a.ddClient.APM.SearchTraces(ctx, req)
				if err == nil {
					step.Output["traces"] = traces.Traces
					step.Output["trace_count"] = len(traces.Traces)
					if a.costTracker != nil {
						a.costTracker.TrackDatadogCall("apm_traces")
					}
				} else {
					step.Output["error"] = err.Error()
				}
			}
		}

	case "query_metrics":
		if a.deepMode && a.ddClient != nil {
			service := getString(action.Parameters, "service")
			metric := getString(action.Parameters, "metric")
			if service != "" && metric != "" {
				query := &datadog.MetricsQuery{
					Query: fmt.Sprintf("avg:%s{service:%s}", metric, service),
					From:  time.Now().Add(-1 * time.Hour),
					To:    time.Now(),
				}
				series, err := a.ddClient.Metrics.QueryMetrics(ctx, query)
				if err == nil {
					step.Output["metrics"] = series
					if a.costTracker != nil {
						a.costTracker.TrackDatadogCall("metrics")
					}
				} else {
					step.Output["error"] = err.Error()
				}
			}
		}

	case "check_service_health":
		if a.deepMode && a.ddClient != nil {
			service := getString(action.Parameters, "service")
			if service != "" {
				health, err := a.ddClient.Metrics.GetServiceHealth(ctx, service)
				if err == nil {
					step.Output["health"] = health
					if a.costTracker != nil {
						a.costTracker.TrackDatadogCall("metrics")
					}
				} else {
					step.Output["error"] = err.Error()
				}
			}
		}

	case "analyze_git_history":
		if a.deepMode && a.gitHistory != nil {
			file := getString(action.Parameters, "file")
			if file != "" {
				history, err := a.gitHistory.GetFileHistory(file, 10)
				if err == nil {
					step.Output["history"] = history
					step.Output["commit_count"] = len(history.Commits)
				} else {
					step.Output["error"] = err.Error()
				}
			}
		}

	case "discover_services":
		if a.deepMode && a.serviceDiscovery != nil {
			result, err := a.serviceDiscovery.DiscoverAll()
			if err == nil {
				step.Output["http_clients"] = len(result.HTTPClients)
				step.Output["grpc_clients"] = len(result.GRPCClients)
				step.Output["database_clients"] = len(result.DatabaseClients)
				step.Output["message_queues"] = len(result.MessageQueues)
				step.Output["services"] = result.ServiceURLs
			} else {
				step.Output["error"] = err.Error()
			}
		}

	case "find_deployments":
		if a.deepMode && a.gitHistory != nil {
			since := time.Now().Add(-7 * 24 * time.Hour)
			deployments, err := a.gitHistory.FindRecentDeployments(since)
			if err == nil {
				step.Output["deployments"] = deployments
				step.Output["deployment_count"] = len(deployments)
			} else {
				step.Output["error"] = err.Error()
			}
		}

	case "correlate_traces":
		if a.deepMode && a.ddClient != nil {
			// This is a placeholder - actual implementation would correlate traces with logs
			service := getString(action.Parameters, "service")
			if service != "" {
				step.Output["info"] = "Trace correlation requires log trace_id linkage"
			}
		}

	case "widen_log_search":
		if a.deepMode && a.ddClient != nil {
			query := getString(action.Parameters, "query")
			hoursBack := getInt(action.Parameters, "hours_back")
			if hoursBack == 0 {
				hoursBack = 6
			}
			if query != "" {
				from := time.Now().Add(-time.Duration(hoursBack) * time.Hour)
				to := time.Now()

				// Note: This requires datadog.SearchRequest to be accessible
				// For now, just record the intention
				step.Output["query"] = query
				step.Output["hours_back"] = hoursBack
				step.Output["from"] = from
				step.Output["to"] = to
				step.Output["info"] = "Log widening requires SearchLogs access"
				if a.costTracker != nil {
					a.costTracker.TrackDatadogCall("logs_v2")
				}
			}
		}

	case "index_codebase":
		if a.analyzer != nil {
			basePath := a.analyzer.GetBasePath()
			index, err := a.indexCodebase(basePath)
			if err == nil {
				step.Output["codebase_structure"] = index
				step.Output["total_files"] = index.TotalFiles
				step.Output["directories"] = len(index.Directories)
			} else {
				step.Output["error"] = err.Error()
			}
		}

	case "aggregate_logs":
		// Re-aggregate logs, optionally filtered by service or status
		logsToAggregate := a.currentLogs
		filterService := getString(action.Parameters, "service")
		filterStatus := getString(action.Parameters, "status")

		if filterService != "" || filterStatus != "" {
			filtered := make([]*models.LogEntry, 0)
			for _, log := range a.currentLogs {
				if filterService != "" && log.Service != filterService {
					continue
				}
				if filterStatus != "" && log.Status != filterStatus {
					continue
				}
				filtered = append(filtered, log)
			}
			logsToAggregate = filtered
		}

		agg := aggregateLogs(logsToAggregate)
		step.Output["aggregation"] = agg
		step.Output["total_logs"] = agg.TotalCount
		step.Output["unique_patterns"] = len(agg.ByErrorPattern)
		step.Output["services_affected"] = len(agg.ByService)
		step.Output["formatted_summary"] = formatAggregation(agg)
	}

	// Track agent step
	if a.costTracker != nil {
		a.costTracker.TrackAgentStep(action.Type)
	}

	return step, nil
}

// synthesizeStep asks Claude to synthesize new information
func (a *Agent) synthesizeStep(ctx context.Context, stepNum int, previousSteps []*AgentStep) (*AgentStep, error) {
	step := &AgentStep{
		StepNumber:  stepNum,
		Action:      "synthesize",
		Description: "Synthesizing findings from previous steps",
		Timestamp:   time.Now(),
	}

	// Build context from previous steps
	context := a.buildStepsContext(previousSteps)

	prompt := fmt.Sprintf(`Based on the investigation so far:

%s

What have you learned? Update your hypothesis and determine if you need more information or if you can now provide a final analysis.

Respond in JSON format with: {"updated_hypothesis": "...", "confidence": 0.0-1.0, "ready_for_final": true/false}`, context)

	response, err := a.provider.CreateMessage(ctx, a.buildAgentSystemPrompt(), prompt, 2048)
	if err != nil {
		return nil, err
	}

	step.Output = map[string]interface{}{
		"synthesis": ExtractTextFromResponse(response),
	}

	return step, nil
}

// generateFinalAnalysis creates the final analysis from all steps
func (a *Agent) generateFinalAnalysis(ctx context.Context, steps []*AgentStep) (*models.AnalysisResult, error) {
	context := a.buildStepsContext(steps)

	prompt := fmt.Sprintf(`Based on this complete investigation:

%s

Provide your final root cause analysis with specific recommendations. Use the standard analysis JSON format.`, context)

	response, err := a.provider.CreateMessage(ctx, SystemPromptRootCause, prompt, 4096)
	if err != nil {
		return nil, err
	}

	responseText := ExtractTextFromResponse(response)
	return ParseAnalysisResponse(responseText, response.Model)
}

// buildStepsContext builds a summary of all steps
func (a *Agent) buildStepsContext(steps []*AgentStep) string {
	var parts []string

	for _, step := range steps {
		parts = append(parts, fmt.Sprintf("\n## Step %d: %s\n", step.StepNumber, step.Description))
		parts = append(parts, fmt.Sprintf("Action: %s\n", step.Action))

		if len(step.Output) > 0 {
			output, _ := json.MarshalIndent(step.Output, "", "  ")
			parts = append(parts, fmt.Sprintf("Results:\n```json\n%s\n```\n", string(output)))
		}
	}

	return strings.Join(parts, "")
}

// Helper functions
func getString(m map[string]interface{}, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

func getMap(m map[string]interface{}, key string) map[string]interface{} {
	if v, ok := m[key].(map[string]interface{}); ok {
		return v
	}
	return make(map[string]interface{})
}

func getInt(m map[string]interface{}, key string) int {
	if v, ok := m[key].(float64); ok {
		return int(v)
	}
	if v, ok := m[key].(int); ok {
		return v
	}
	return 0
}

// readFullFile reads complete file contents with size limits
func (a *Agent) readFullFile(filePath string) (string, error) {
	const maxFileSize = 1024 * 1024 // 1MB limit

	// Handle relative paths
	if !filepath.IsAbs(filePath) && a.analyzer != nil {
		basePath := a.analyzer.GetBasePath()
		filePath = filepath.Join(basePath, filePath)
	}

	// Check file size
	info, err := os.Stat(filePath)
	if err != nil {
		return "", fmt.Errorf("file not found: %w", err)
	}

	if info.Size() > maxFileSize {
		return "", fmt.Errorf("file too large: %d bytes (max %d)", info.Size(), maxFileSize)
	}

	// Read file
	content, err := os.ReadFile(filePath)
	if err != nil {
		return "", fmt.Errorf("failed to read file: %w", err)
	}

	return string(content), nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// LogAggregation holds aggregated log statistics
type LogAggregation struct {
	TotalCount       int                       `json:"total_count"`
	ByService        map[string]int            `json:"by_service"`
	ByStatus         map[string]int            `json:"by_status"`
	ByErrorPattern   map[string]*ErrorPattern  `json:"by_error_pattern"`
	TimeDistribution map[string]int            `json:"time_distribution"` // hourly buckets
}

// ErrorPattern represents a grouped error pattern with count
type ErrorPattern struct {
	Pattern    string   `json:"pattern"`
	Count      int      `json:"count"`
	Services   []string `json:"services"`
	FirstSeen  string   `json:"first_seen"`
	LastSeen   string   `json:"last_seen"`
	SampleLogs []string `json:"sample_logs"` // First 3 sample messages
}

// aggregateLogs analyzes logs and returns aggregated statistics
func aggregateLogs(logs []*models.LogEntry) *LogAggregation {
	agg := &LogAggregation{
		TotalCount:       len(logs),
		ByService:        make(map[string]int),
		ByStatus:         make(map[string]int),
		ByErrorPattern:   make(map[string]*ErrorPattern),
		TimeDistribution: make(map[string]int),
	}

	if len(logs) == 0 {
		return agg
	}

	serviceSet := make(map[string]map[string]bool) // pattern -> services

	for _, log := range logs {
		// Count by service
		agg.ByService[log.Service]++

		// Count by status
		agg.ByStatus[log.Status]++

		// Count by time bucket (hourly)
		hourBucket := log.Timestamp.Format("2006-01-02 15:00")
		agg.TimeDistribution[hourBucket]++

		// Group by error pattern (normalize the message)
		pattern := normalizeErrorMessage(log.Message)
		if _, exists := agg.ByErrorPattern[pattern]; !exists {
			agg.ByErrorPattern[pattern] = &ErrorPattern{
				Pattern:    pattern,
				Count:      0,
				Services:   make([]string, 0),
				FirstSeen:  log.Timestamp.Format("2006-01-02 15:04:05"),
				LastSeen:   log.Timestamp.Format("2006-01-02 15:04:05"),
				SampleLogs: make([]string, 0, 3),
			}
			serviceSet[pattern] = make(map[string]bool)
		}

		ep := agg.ByErrorPattern[pattern]
		ep.Count++

		// Track services
		if !serviceSet[pattern][log.Service] {
			serviceSet[pattern][log.Service] = true
			ep.Services = append(ep.Services, log.Service)
		}

		// Update time range
		if log.Timestamp.Format("2006-01-02 15:04:05") < ep.FirstSeen {
			ep.FirstSeen = log.Timestamp.Format("2006-01-02 15:04:05")
		}
		if log.Timestamp.Format("2006-01-02 15:04:05") > ep.LastSeen {
			ep.LastSeen = log.Timestamp.Format("2006-01-02 15:04:05")
		}

		// Keep sample logs (first 3)
		if len(ep.SampleLogs) < 3 {
			ep.SampleLogs = append(ep.SampleLogs, log.Message)
		}
	}

	return agg
}

// normalizeErrorMessage extracts a pattern from an error message
// by removing variable parts like IDs, timestamps, numbers, etc.
func normalizeErrorMessage(msg string) string {
	// Truncate to first 100 chars for pattern matching
	if len(msg) > 100 {
		msg = msg[:100]
	}

	// Common patterns to normalize
	replacements := []struct {
		pattern string
		replace string
	}{
		// UUIDs
		{`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`, "<UUID>"},
		// Hex IDs
		{`[0-9a-fA-F]{24,}`, "<ID>"},
		// IP addresses
		{`\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}`, "<IP>"},
		// Port numbers
		{`:\d{2,5}`, ":<PORT>"},
		// Numbers (but not in words)
		{`\b\d+\b`, "<N>"},
		// Timestamps
		{`\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}`, "<TIME>"},
		// File paths with line numbers
		{`:[0-9]+:`, ":<LINE>:"},
	}

	result := msg
	for _, r := range replacements {
		// Simple replacement without full regex for performance
		// In production, use regexp.MustCompile with caching
		result = strings.ReplaceAll(result, r.pattern, r.replace)
	}

	// Also do simple number replacement
	var normalized strings.Builder
	inNumber := false
	for _, c := range result {
		if c >= '0' && c <= '9' {
			if !inNumber {
				normalized.WriteString("<N>")
				inNumber = true
			}
		} else {
			inNumber = false
			normalized.WriteRune(c)
		}
	}

	return normalized.String()
}

// formatAggregation formats log aggregation for prompt context
func formatAggregation(agg *LogAggregation) string {
	var parts []string

	parts = append(parts, "\n## Log Aggregation Summary\n")
	parts = append(parts, fmt.Sprintf("**Total Logs Analyzed:** %d\n", agg.TotalCount))

	// By status
	if len(agg.ByStatus) > 0 {
		parts = append(parts, "\n### By Status\n")
		for status, count := range agg.ByStatus {
			pct := float64(count) / float64(agg.TotalCount) * 100
			parts = append(parts, fmt.Sprintf("- %s: %d (%.1f%%)\n", status, count, pct))
		}
	}

	// By service
	if len(agg.ByService) > 0 {
		parts = append(parts, "\n### By Service\n")
		for service, count := range agg.ByService {
			pct := float64(count) / float64(agg.TotalCount) * 100
			parts = append(parts, fmt.Sprintf("- %s: %d (%.1f%%)\n", service, count, pct))
		}
	}

	// Error patterns (top 5 by count)
	if len(agg.ByErrorPattern) > 0 {
		parts = append(parts, "\n### Top Error Patterns\n")

		// Sort patterns by count (simple bubble sort for small lists)
		type patternCount struct {
			pattern string
			ep      *ErrorPattern
		}
		patterns := make([]patternCount, 0, len(agg.ByErrorPattern))
		for p, ep := range agg.ByErrorPattern {
			patterns = append(patterns, patternCount{p, ep})
		}
		for i := 0; i < len(patterns)-1; i++ {
			for j := 0; j < len(patterns)-i-1; j++ {
				if patterns[j].ep.Count < patterns[j+1].ep.Count {
					patterns[j], patterns[j+1] = patterns[j+1], patterns[j]
				}
			}
		}

		for i, pc := range patterns {
			if i >= 5 {
				parts = append(parts, fmt.Sprintf("- ... and %d more patterns\n", len(patterns)-5))
				break
			}
			pct := float64(pc.ep.Count) / float64(agg.TotalCount) * 100
			parts = append(parts, fmt.Sprintf("\n**Pattern %d:** %d occurrences (%.1f%%)\n", i+1, pc.ep.Count, pct))
			parts = append(parts, fmt.Sprintf("- Services: %s\n", strings.Join(pc.ep.Services, ", ")))
			parts = append(parts, fmt.Sprintf("- Time range: %s to %s\n", pc.ep.FirstSeen, pc.ep.LastSeen))
			if len(pc.ep.SampleLogs) > 0 {
				parts = append(parts, fmt.Sprintf("- Sample: `%s`\n", truncateString(pc.ep.SampleLogs[0], 80)))
			}
		}
	}

	// Time distribution
	if len(agg.TimeDistribution) > 1 {
		parts = append(parts, "\n### Time Distribution\n")
		for hour, count := range agg.TimeDistribution {
			parts = append(parts, fmt.Sprintf("- %s: %d logs\n", hour, count))
		}
	}

	return strings.Join(parts, "")
}

func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

// CodebaseIndex represents a structured overview of the codebase
type CodebaseIndex struct {
	TotalFiles   int                       `json:"total_files"`
	Directories  map[string]*DirectoryInfo `json:"directories"`
	FilesByType  map[string]int            `json:"files_by_type"`
	LargestFiles []FileInfo                `json:"largest_files"`
}

// DirectoryInfo contains information about a directory
type DirectoryInfo struct {
	Path      string   `json:"path"`
	FileCount int      `json:"file_count"`
	Files     []string `json:"files"`
}

// FileInfo contains basic file information
type FileInfo struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// indexCodebase scans the codebase and builds a structural index
func (a *Agent) indexCodebase(basePath string) (*CodebaseIndex, error) {
	index := &CodebaseIndex{
		Directories: make(map[string]*DirectoryInfo),
		FilesByType: make(map[string]int),
		LargestFiles: make([]FileInfo, 0),
	}

	// Walk the directory tree
	err := filepath.Walk(basePath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // Skip errors, continue walking
		}

		// Skip hidden directories and common ignore patterns
		if info.IsDir() {
			name := info.Name()
			if name[0] == '.' || name == "node_modules" || name == "vendor" || name == "__pycache__" {
				return filepath.SkipDir
			}

			// Record directory
			relPath, _ := filepath.Rel(basePath, path)
			if relPath == "." {
				relPath = ""
			}
			index.Directories[relPath] = &DirectoryInfo{
				Path:      relPath,
				FileCount: 0,
				Files:     make([]string, 0),
			}
			return nil
		}

		// Skip hidden files
		if info.Name()[0] == '.' {
			return nil
		}

		// Record file
		index.TotalFiles++
		relPath, _ := filepath.Rel(basePath, path)
		dirPath := filepath.Dir(relPath)
		if dirPath == "." {
			dirPath = ""
		}

		if dirInfo, exists := index.Directories[dirPath]; exists {
			dirInfo.FileCount++
			dirInfo.Files = append(dirInfo.Files, info.Name())
		}

		// Track by extension
		ext := filepath.Ext(path)
		if ext != "" {
			index.FilesByType[ext]++
		}

		// Track large files (top 10)
		if len(index.LargestFiles) < 10 {
			index.LargestFiles = append(index.LargestFiles, FileInfo{
				Path: relPath,
				Size: info.Size(),
			})
		} else {
			// Check if this file is larger than the smallest in our list
			minIdx := 0
			minSize := index.LargestFiles[0].Size
			for i, f := range index.LargestFiles {
				if f.Size < minSize {
					minIdx = i
					minSize = f.Size
				}
			}
			if info.Size() > minSize {
				index.LargestFiles[minIdx] = FileInfo{
					Path: relPath,
					Size: info.Size(),
				}
			}
		}

		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("failed to index codebase: %w", err)
	}

	return index, nil
}

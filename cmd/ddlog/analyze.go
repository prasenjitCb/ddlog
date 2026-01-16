package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"github.com/yourusername/ddlog/internal/ai"
	"github.com/yourusername/ddlog/internal/correlator"
	"github.com/yourusername/ddlog/internal/cost"
	"github.com/yourusername/ddlog/internal/datadog"
	"github.com/yourusername/ddlog/internal/discovery"
	"github.com/yourusername/ddlog/internal/git"
	"github.com/yourusername/ddlog/internal/tui"
	"github.com/yourusername/ddlog/pkg/config"
	"github.com/yourusername/ddlog/pkg/models"
)

var (
	analyzeQueryFlag         string
	analyzeFromFlag          string
	analyzeCodePathFlag      string
	analyzeRepoFlag          string
	analyzePromptFlag        string
	analyzeModeFlag          string
	analyzeModelFlag         string
	analyzeOutputFlag        string
	analyzeMaxTokens         int
	analyzeLimitFlag         int
	analyzeDeepFlag          bool
	analyzeMaxStepsFlag      int
	analyzeNoInteractiveFlag bool
)

var analyzeCmd = &cobra.Command{
	Use:   "analyze",
	Short: "Analyze logs with Claude AI",
	Long: `Use Claude AI to perform intelligent root cause analysis on Datadog logs.

This command:
- Retrieves logs from Datadog based on your query
- Optionally correlates with your codebase
- Sends to Claude for AI-powered analysis
- Provides root cause identification and fix recommendations

Modes:
- direct: Single-pass analysis with Claude (default)
- agent: Multi-step autonomous analysis with code correlation

Examples:
  # Basic analysis of recent errors
  ddlog analyze --query "service:api status:error" --from 1h

  # Analyze with code correlation
  ddlog analyze --query "status:error" --code-path ./backend

  # Custom analysis prompt
  ddlog analyze --query "panic" --prompt "Focus on memory leaks"

  # Agent mode with multi-step analysis
  ddlog analyze --query "status:error" --mode agent --code-path ./backend

  # Analyze with remote repository
  ddlog analyze --query "status:error" --repo https://github.com/user/repo

  # Use specific Claude model (Bedrock)
  ddlog analyze --query "status:error" --model anthropic.claude-3-haiku-20240307-v1:0

  # JSON output
  ddlog analyze --query "status:error" --output json

Available Bedrock Models:
  - us.anthropic.claude-sonnet-4-5-20250929-v1:0 (Latest, most capable, default)
  - anthropic.claude-3-5-sonnet-20240620-v1:0    (Previous generation)
  - anthropic.claude-3-sonnet-20240229-v1:0      (Good balance)
  - anthropic.claude-3-haiku-20240307-v1:0       (Fast and cheap)
  - anthropic.claude-v2:1                        (Legacy)`,
	PreRunE: func(cmd *cobra.Command, args []string) error {
		if err := initializeClients(); err != nil {
			return err
		}

		// Validate that either Anthropic API key or AWS is configured
		if cfg.Anthropic.APIKey == "" && !cfg.Anthropic.UseBedrock {
			// Check if AWS is configured
			if os.Getenv("AWS_PROFILE") == "" && os.Getenv("AWS_ACCESS_KEY_ID") == "" {
				return fmt.Errorf("either ANTHROPIC_API_KEY or AWS credentials (for Bedrock) are required.\n" +
					"Set ANTHROPIC_API_KEY or configure AWS CLI with 'aws configure' or 'aws configure sso'")
			}
		}

		return nil
	},
	RunE: runAnalyze,
}

func init() {
	rootCmd.AddCommand(analyzeCmd)

	analyzeCmd.Flags().StringVarP(&analyzeQueryFlag, "query", "q", "", "Query to find logs to analyze (required)")
	analyzeCmd.Flags().StringVar(&analyzeFromFlag, "from", "1h", "Time range for logs (e.g., '1h', '30m')")
	analyzeCmd.Flags().StringVar(&analyzeCodePathFlag, "code-path", "", "Path to codebase for correlation")
	analyzeCmd.Flags().StringVar(&analyzeRepoFlag, "repo", "", "Git repository URL to clone and analyze")
	analyzeCmd.Flags().StringVar(&analyzePromptFlag, "prompt", "", "Custom analysis prompt")
	analyzeCmd.Flags().StringVar(&analyzeModeFlag, "mode", "direct", "Analysis mode (direct, agent)")
	analyzeCmd.Flags().StringVar(&analyzeModelFlag, "model", "", "Claude model to use (e.g., anthropic.claude-3-5-sonnet-20240620-v1:0)")
	analyzeCmd.Flags().StringVarP(&analyzeOutputFlag, "output", "o", "text", "Output format (text, json)")
	analyzeCmd.Flags().IntVar(&analyzeMaxTokens, "max-tokens", 4096, "Maximum tokens for Claude response")
	analyzeCmd.Flags().IntVarP(&analyzeLimitFlag, "limit", "l", 10, "Maximum number of logs to analyze")
	analyzeCmd.Flags().BoolVar(&analyzeDeepFlag, "deep", false, "Enable deep analysis mode with APM, metrics, and git history")
	analyzeCmd.Flags().IntVar(&analyzeMaxStepsFlag, "max-steps", 0, "Maximum agent steps (default: 5 for normal, 20 for deep)")
	analyzeCmd.Flags().BoolVar(&analyzeNoInteractiveFlag, "no-interactive", false, "Skip interactive chat prompt after analysis")

	analyzeCmd.MarkFlagRequired("query")
}

func runAnalyze(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	// Initialize cost tracker
	costTracker := cost.NewCostTracker()

	if verboseFlag {
		fmt.Fprintf(os.Stderr, "Starting analysis with Claude (%s)...\n", cfg.Anthropic.Model)
	}

	// Handle repository cloning if --repo is specified
	codePath := analyzeCodePathFlag
	var cleanupFunc func()

	if analyzeRepoFlag != "" {
		if verboseFlag {
			fmt.Fprintf(os.Stderr, "Cloning repository %s...\n", analyzeRepoFlag)
		}

		// Get cache directory
		cacheDir, err := config.GetCacheDir()
		if err != nil {
			return fmt.Errorf("failed to get cache directory: %w", err)
		}

		// Create git client
		gitClient, err := git.NewClient(cacheDir, verboseFlag)
		if err != nil {
			return fmt.Errorf("failed to create git client: %w", err)
		}

		// Clone repository
		result, err := gitClient.CloneWithDefaults(ctx, analyzeRepoFlag)
		if err != nil {
			return fmt.Errorf("failed to clone repository: %w", err)
		}

		codePath = result.LocalPath

		if verboseFlag {
			fmt.Fprintf(os.Stderr, "Repository cloned to %s (commit: %s)\n",
				result.LocalPath, result.CommitHash[:7])
		}

		// Note: We don't cleanup the cloned repo since it's cached for future use
		cleanupFunc = nil
	}

	// Use cleanup function if set
	if cleanupFunc != nil {
		defer cleanupFunc()
	}

	// Determine which model to use
	modelToUse := cfg.Anthropic.Model
	if analyzeModelFlag != "" {
		modelToUse = analyzeModelFlag
		if verboseFlag {
			fmt.Fprintf(os.Stderr, "Using custom model: %s\n", modelToUse)
		}
	}

	// Create AI provider (Anthropic or Bedrock)
	baseProvider, err := ai.NewProvider(ctx, ai.ProviderConfig{
		Model:           modelToUse,
		AnthropicAPIKey: cfg.Anthropic.APIKey,
		AWSProfile:      cfg.Anthropic.AWSProfile,
		AWSRegion:       cfg.Anthropic.AWSRegion,
		UseBedrock:      cfg.Anthropic.UseBedrock,
	})
	if err != nil {
		return fmt.Errorf("failed to create AI provider: %w", err)
	}

	// Wrap provider with cost tracking
	provider := &ai.TrackedProvider{
		Provider: baseProvider,
		Tracker:  costTracker,
	}

	// Wrap provider to work with existing code
	claudeClient := &aiProviderAdapter{provider: provider}

	// Search for logs
	qb := datadog.NewQueryBuilder().
		WithQuery(analyzeQueryFlag).
		WithLimit(analyzeLimitFlag)

	if analyzeFromFlag != "" {
		from, to, err := datadog.ParseTimeRange(analyzeFromFlag)
		if err == nil {
			qb.WithTimeRange(from, to)
		}
	}

	req := qb.BuildRequest()

	if verboseFlag {
		fmt.Fprintf(os.Stderr, "Searching Datadog logs...\n")
	}

	searchResp, err := ddClient.SearchLogs(ctx, req)
	if err != nil {
		return fmt.Errorf("failed to search logs: %w", err)
	}

	if len(searchResp.Logs) == 0 {
		fmt.Println("No logs found matching the query")
		return nil
	}

	if verboseFlag {
		fmt.Fprintf(os.Stderr, "Found %d logs to analyze\n", len(searchResp.Logs))
	}

	// Optionally correlate with code
	var correlation *correlator.CorrelationResult
	if codePath != "" {
		if verboseFlag {
			fmt.Fprintf(os.Stderr, "Correlating with codebase at %s...\n", codePath)
		}

		corr := correlator.NewCorrelator(codePath)
		opts := correlator.CorrelationOptions{
			BasePath:       codePath,
			MaxMatches:     5,
			IncludeContext: true,
			ContextLines:   3,
		}

		// Correlate the first log (or the one with a stack trace)
		for _, log := range searchResp.Logs {
			if log.HasStackTrace() || log.HasError() {
				correlation, err = corr.CorrelateLog(log, opts)
				if err != nil && verboseFlag {
					fmt.Fprintf(os.Stderr, "Warning: correlation failed: %v\n", err)
				}
				break
			}
		}
	}

	// Build prompt based on mode
	var systemPrompt, userPrompt string

	switch analyzeModeFlag {
	case "direct":
		systemPrompt = ai.SystemPromptRootCause
		userPrompt = ai.BuildRootCausePrompt(searchResp.Logs, correlation, "")

		// Add custom prompt if provided
		if analyzePromptFlag != "" {
			userPrompt += fmt.Sprintf("\n\nAdditional instructions: %s", analyzePromptFlag)
		}

	case "agent":
		// Determine max steps
		maxSteps := 5
		if analyzeDeepFlag {
			maxSteps = 20
		}
		if analyzeMaxStepsFlag > 0 {
			maxSteps = analyzeMaxStepsFlag
		}

		// Create agent config
		agentConfig := ai.AgentConfig{
			CodePath:    codePath,
			MaxSteps:    maxSteps,
			Verbose:     verboseFlag,
			DeepMode:    analyzeDeepFlag,
			DDClient:    ddClient,
			CostTracker: costTracker,
		}

		// Initialize deep mode components
		if analyzeDeepFlag {
			if codePath != "" {
				// Service discovery
				agentConfig.ServiceDiscovery = discovery.NewServiceDiscovery(codePath)

				// Git history analyzer
				cacheDir, err := config.GetCacheDir()
				if err == nil {
					gitClient, err := git.NewClient(cacheDir, verboseFlag)
					if err == nil {
						analyzer, err := gitClient.GetHistoryAnalyzer(codePath)
						if err == nil {
							agentConfig.GitHistory = analyzer
						}
					}
				}
			}
		}

		agent := ai.NewAgent(provider, agentConfig)

		if verboseFlag {
			mode := "normal"
			if analyzeDeepFlag {
				mode = "DEEP"
			}
			fmt.Fprintf(os.Stderr, "Running agent mode (%s) with max %d steps...\n",
				mode, maxSteps)
		}

		// Run autonomous analysis
		agentResult, err := agent.RunAnalysis(ctx, searchResp.Logs, correlation)
		if err != nil {
			return fmt.Errorf("agent analysis failed: %w", err)
		}

		// Attach cost summary to result
		if analyzeDeepFlag {
			agentResult.CostSummary = costTracker.CalculateTotalCost()
		}

		// Output agent results
		switch analyzeOutputFlag {
		case "json":
			return outputAgentJSON(agentResult)
		case "text":
			// Show initial analysis
			if err := outputAgentText(agentResult); err != nil {
				return err
			}

			// Display cost summary
			if analyzeDeepFlag && agentResult.CostSummary != nil {
				fmt.Println("\n" + strings.Repeat("=", 80))
				fmt.Println(costTracker.DisplaySummary())
				fmt.Println(strings.Repeat("=", 80))
			}

			// Check if interactive mode is disabled
			if analyzeNoInteractiveFlag {
				fmt.Println("\nAnalysis complete.")
				return nil
			}

			// Ask user if they want to continue with interactive chat
			fmt.Println("\n" + strings.Repeat("=", 80))
			fmt.Print("Would you like to continue with interactive chat for follow-up questions? [y/N]: ")

			reader := bufio.NewReader(os.Stdin)
			response, err := reader.ReadString('\n')
			if err != nil {
				// If we can't read input (e.g., piped input), skip interactive mode
				return nil
			}

			response = strings.TrimSpace(strings.ToLower(response))
			if response != "y" && response != "yes" {
				fmt.Println("Analysis complete. Exiting.")
				return nil
			}

			// Launch interactive TUI
			fmt.Println("\nLaunching interactive chat mode...")
			fmt.Println("Ask follow-up questions or type 'exit' to quit.")
			fmt.Println(strings.Repeat("=", 80))

			// Build conversation context
			tuiContext := &tui.ConversationContext{
				InitialLogs:     searchResp.Logs,
				InitialAnalysis: agentResult,
				Messages:        make([]tui.ChatMessage, 0),
				AgentSteps:      agentResult.Steps,
				FilesRead:       make(map[string]string),
				CurrentLimit:    analyzeLimitFlag,
				CodePath:        codePath,
				Query:           analyzeQueryFlag,
			}

			// Launch TUI
			if err := tui.LaunchInteractiveChat(agentResult, agent, provider, tuiContext); err != nil {
				return fmt.Errorf("interactive chat error: %w", err)
			}

			return nil
		default:
			return fmt.Errorf("unknown output format: %s", analyzeOutputFlag)
		}

	default:
		return fmt.Errorf("unknown mode: %s", analyzeModeFlag)
	}

	// Send to Claude
	if verboseFlag {
		fmt.Fprintf(os.Stderr, "Sending to Claude for analysis...\n")
	}

	response, err := claudeClient.CreateMessage(ctx, systemPrompt, userPrompt, analyzeMaxTokens)
	if err != nil {
		return fmt.Errorf("Claude API error: %w", err)
	}

	// Extract and parse response
	responseText := ai.ExtractTextFromResponse(response)
	if responseText == "" {
		return fmt.Errorf("empty response from Claude")
	}

	result, err := ai.ParseAnalysisResponse(responseText, response.Model)
	if err != nil && verboseFlag {
		fmt.Fprintf(os.Stderr, "Warning: failed to parse structured response: %v\n", err)
	}

	// Set metadata
	result.AnalyzedAt = time.Now()

	// Output results
	switch analyzeOutputFlag {
	case "json":
		return outputAnalysisJSON(result)
	case "text":
		return outputAnalysisText(result)
	default:
		return fmt.Errorf("unknown output format: %s", analyzeOutputFlag)
	}
}

func outputAnalysisJSON(result *models.AnalysisResult) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(result)
}

func outputAnalysisText(result *models.AnalysisResult) error {
	// Colors
	titleColor := color.New(color.FgCyan, color.Bold).SprintFunc()
	successColor := color.New(color.FgGreen).SprintFunc()
	warningColor := color.New(color.FgYellow).SprintFunc()
	errorColor := color.New(color.FgRed).SprintFunc()
	infoColor := color.New(color.FgBlue).SprintFunc()

	// Header
	fmt.Printf("\n%s AI Analysis Report\n", titleColor("🤖"))
	fmt.Printf("Model: %s\n", result.Model)
	fmt.Printf("Analyzed: %s\n", result.AnalyzedAt.Format("2006-01-02 15:04:05"))
	fmt.Println(strings.Repeat("=", 80))

	// Summary
	fmt.Printf("\n%s Summary\n", titleColor("📋"))
	fmt.Printf("%s\n", result.Summary)

	// Severity
	if result.Severity != "" {
		severityColor := infoColor
		switch result.Severity {
		case "critical":
			severityColor = errorColor
		case "high":
			severityColor = warningColor
		}
		fmt.Printf("\nSeverity: %s\n", severityColor(strings.ToUpper(result.Severity)))
	}

	// Root Cause
	if result.RootCause != nil {
		fmt.Printf("\n%s Root Cause Analysis\n", titleColor("🔍"))
		fmt.Printf("\n%s\n", result.RootCause.Description)
		fmt.Printf("\nConfidence: %.0f%%\n", result.RootCause.Confidence*100)
		fmt.Printf("Category: %s\n", result.RootCause.Category)

		if len(result.RootCause.Evidence) > 0 {
			fmt.Printf("\n%s Evidence:\n", infoColor("📊"))
			for i, evidence := range result.RootCause.Evidence {
				fmt.Printf("  %d. [%s] %s\n", i+1, evidence.Type, evidence.Description)
				if evidence.Source != "" {
					fmt.Printf("     Source: %s", evidence.Source)
					if evidence.LineNumber > 0 {
						fmt.Printf(":%d", evidence.LineNumber)
					}
					fmt.Println()
				}
			}
		}
	}

	// Code References
	if len(result.CodeReferences) > 0 {
		fmt.Printf("\n%s Code References\n", titleColor("📄"))
		for _, ref := range result.CodeReferences {
			fmt.Printf("\n• %s:%d", ref.File, ref.Line)
			if ref.Function != "" {
				fmt.Printf(" (%s)", ref.Function)
			}
			if ref.Relevance > 0 {
				fmt.Printf(" - Relevance: %.0f%%", ref.Relevance*100)
			}
			fmt.Println()
			if ref.Annotation != "" {
				fmt.Printf("  %s\n", ref.Annotation)
			}
			if ref.Context != "" {
				fmt.Printf("  ```\n  %s\n  ```\n", ref.Context)
			}
		}
	}

	// Recommendations
	if len(result.Recommendations) > 0 {
		fmt.Printf("\n%s Recommendations\n", titleColor("💡"))
		for i, rec := range result.Recommendations {
			priorityColor := infoColor
			switch rec.Priority {
			case "high":
				priorityColor = errorColor
			case "medium":
				priorityColor = warningColor
			case "low":
				priorityColor = successColor
			}

			fmt.Printf("\n%d. %s [%s]\n", i+1, rec.Title, priorityColor(strings.ToUpper(rec.Priority)))
			fmt.Printf("   %s\n", rec.Description)

			if len(rec.Steps) > 0 {
				fmt.Printf("\n   Steps:\n")
				for j, step := range rec.Steps {
					fmt.Printf("   %d. %s\n", j+1, step)
				}
			}

			if len(rec.CodeChanges) > 0 {
				fmt.Printf("\n   Suggested Code Changes:\n")
				for _, change := range rec.CodeChanges {
					fmt.Printf("\n   📝 %s", change.File)
					if change.Line > 0 {
						fmt.Printf(":%d", change.Line)
					}
					fmt.Println()
					fmt.Printf("   %s\n", change.Description)

					if change.Before != "" && change.After != "" {
						fmt.Printf("\n   Before:\n   ```\n   %s\n   ```\n", change.Before)
						fmt.Printf("\n   After:\n   ```\n   %s\n   ```\n", change.After)
					}

					if change.Reason != "" {
						fmt.Printf("\n   Why: %s\n", change.Reason)
					}
				}
			}

			if len(rec.References) > 0 {
				fmt.Printf("\n   References:\n")
				for _, ref := range rec.References {
					fmt.Printf("   - %s\n", ref)
				}
			}
		}
	}

	// Service Impact
	if result.ServiceImpact != nil {
		fmt.Printf("\n%s Service Impact\n", titleColor("⚠️"))
		fmt.Printf("Level: %s\n", result.ServiceImpact.ImpactLevel)
		fmt.Printf("%s\n", result.ServiceImpact.Description)

		if len(result.ServiceImpact.AffectedServices) > 0 {
			fmt.Printf("\nAffected Services: %s\n", strings.Join(result.ServiceImpact.AffectedServices, ", "))
		}

		if result.ServiceImpact.UserImpact != "" {
			fmt.Printf("User Impact: %s\n", result.ServiceImpact.UserImpact)
		}
	}

	fmt.Println()
	return nil
}

// aiProviderAdapter adapts the Provider interface to work with existing client code
type aiProviderAdapter struct {
	provider ai.Provider
}

// CreateMessage adapts the Provider interface
func (a *aiProviderAdapter) CreateMessage(ctx context.Context, systemPrompt, userPrompt string, maxTokens int) (*ai.AnalysisResponse, error) {
	return a.provider.CreateMessage(ctx, systemPrompt, userPrompt, maxTokens)
}

func outputAgentJSON(result *ai.AgentResult) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(result)
}

func outputAgentText(result *ai.AgentResult) error {
	// Colors
	titleColor := color.New(color.FgCyan, color.Bold).SprintFunc()
	successColor := color.New(color.FgGreen).SprintFunc()
	infoColor := color.New(color.FgBlue).SprintFunc()
	stepColor := color.New(color.FgMagenta).SprintFunc()

	// Header
	fmt.Printf("\n%s AI Agent Analysis Report\n", titleColor("🤖"))
	fmt.Printf("Total Steps: %d\n", result.TotalSteps)
	fmt.Printf("Duration: %s\n", result.AnalysisDuration)
	fmt.Println(strings.Repeat("=", 80))

	// Show each step
	fmt.Printf("\n%s Analysis Steps\n", titleColor("🔄"))
	for _, step := range result.Steps {
		fmt.Printf("\n%s Step %d: %s\n", stepColor("→"), step.StepNumber, step.Description)
		fmt.Printf("  Action: %s\n", step.Action)
		fmt.Printf("  Time: %s\n", step.Timestamp.Format("15:04:05"))

		if len(step.Input) > 0 {
			fmt.Printf("  %s Input:\n", infoColor("📥"))
			for k, v := range step.Input {
				fmt.Printf("    %s: %v\n", k, v)
			}
		}

		if len(step.Output) > 0 {
			fmt.Printf("  %s Output:\n", successColor("📤"))
			for k, v := range step.Output {
				// Truncate large output for readability
				str := fmt.Sprintf("%v", v)
				if len(str) > 200 {
					str = str[:197] + "..."
				}
				fmt.Printf("    %s: %s\n", k, str)
			}
		}
	}

	// Show final analysis using the existing function
	fmt.Printf("\n%s Final Analysis\n", titleColor("📊"))
	fmt.Println(strings.Repeat("=", 80))

	if result.FinalAnalysis != nil {
		return outputAnalysisText(result.FinalAnalysis)
	}

	return nil
}

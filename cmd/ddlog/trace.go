package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/fatih/color"
	"github.com/olekukonko/tablewriter"
	"github.com/spf13/cobra"
	"github.com/yourusername/ddlog/internal/correlator"
	"github.com/yourusername/ddlog/internal/datadog"
	"github.com/yourusername/ddlog/pkg/models"
)

var (
	traceLogIDFlag   string
	traceQueryFlag   string
	traceCodePathFlag string
	traceOutputFlag  string
)

var traceCmd = &cobra.Command{
	Use:   "trace",
	Short: "Parse stack traces and correlate with code",
	Long: `Parse stack traces from Datadog logs and correlate them with your codebase.

This command helps you:
- Parse stack traces from logs (Go, Python, Java, JavaScript)
- Match stack frames to actual files in your codebase
- Display code context around each frame
- Search for error messages in your code

Examples:
  # Analyze a specific log by ID
  ddlog trace --log-id abc123 --code-path ./myapp

  # Find logs with stack traces and analyze them
  ddlog trace --query "service:api status:error" --code-path ./myapp

  # Output as JSON for further processing
  ddlog trace --query "status:error" --code-path ./myapp --output json`,
	PreRunE: func(cmd *cobra.Command, args []string) error {
		return initializeClients()
	},
	RunE: runTrace,
}

func init() {
	rootCmd.AddCommand(traceCmd)

	traceCmd.Flags().StringVar(&traceLogIDFlag, "log-id", "", "Specific log ID to analyze")
	traceCmd.Flags().StringVarP(&traceQueryFlag, "query", "q", "", "Query to find logs with stack traces")
	traceCmd.Flags().StringVar(&traceCodePathFlag, "code-path", ".", "Path to codebase for correlation")
	traceCmd.Flags().StringVarP(&traceOutputFlag, "output", "o", "table", "Output format (table, json)")

	traceCmd.MarkFlagRequired("code-path")
}

func runTrace(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	// Must provide either log-id or query
	if traceLogIDFlag == "" && traceQueryFlag == "" {
		return fmt.Errorf("must provide either --log-id or --query")
	}

	// Create correlator
	corr := correlator.NewCorrelator(traceCodePathFlag)
	opts := correlator.CorrelationOptions{
		BasePath:       traceCodePathFlag,
		MaxMatches:     10,
		IncludeContext: true,
		ContextLines:   3,
	}

	var logs []*models.LogEntry

	// Get logs
	if traceLogIDFlag != "" {
		// Get specific log
		log, err := ddClient.GetLog(ctx, traceLogIDFlag)
		if err != nil {
			return fmt.Errorf("failed to get log: %w", err)
		}
		logs = append(logs, log)
	} else {
		// Search for logs
		qb := datadog.NewQueryBuilder().WithQuery(traceQueryFlag).WithLimit(10)
		req := qb.BuildRequest()

		resp, err := ddClient.SearchLogs(ctx, req)
		if err != nil {
			return fmt.Errorf("failed to search logs: %w", err)
		}

		// Filter logs with stack traces
		for _, log := range resp.Logs {
			if log.HasStackTrace() {
				logs = append(logs, log)
			}
		}

		if len(logs) == 0 {
			fmt.Println("No logs with stack traces found")
			return nil
		}
	}

	// Analyze each log
	var results []*correlator.CorrelationResult
	for _, log := range logs {
		if verboseFlag {
			fmt.Fprintf(os.Stderr, "Analyzing log %s...\n", log.ID)
		}

		result, err := corr.CorrelateLog(log, opts)
		if err != nil {
			if verboseFlag {
				fmt.Fprintf(os.Stderr, "Warning: failed to correlate log %s: %v\n", log.ID, err)
			}
			continue
		}

		results = append(results, result)
	}

	if len(results) == 0 {
		fmt.Println("No correlation results found")
		return nil
	}

	// Output results
	switch traceOutputFlag {
	case "json":
		return outputTraceJSON(results)
	case "table":
		return outputTraceTable(results)
	default:
		return fmt.Errorf("unknown output format: %s", traceOutputFlag)
	}
}

func outputTraceJSON(results []*correlator.CorrelationResult) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(results)
}

func outputTraceTable(results []*correlator.CorrelationResult) error {
	// Colors
	errorColor := color.New(color.FgRed).SprintFunc()
	successColor := color.New(color.FgGreen).SprintFunc()
	warningColor := color.New(color.FgYellow).SprintFunc()
	infoColor := color.New(color.FgCyan).SprintFunc()

	for i, result := range results {
		if i > 0 {
			fmt.Println("\n" + strings.Repeat("=", 80))
		}

		// Log header
		fmt.Printf("\n%s Log Analysis\n", infoColor("📋"))
		if result.LogEntry != nil {
			fmt.Printf("  Service: %s\n", result.LogEntry.Service)
			fmt.Printf("  Status:  %s\n", result.LogEntry.Status)
			fmt.Printf("  Time:    %s\n", result.LogEntry.Timestamp.Format("2006-01-02 15:04:05"))
		}

		// Summary
		fmt.Printf("\n%s %s\n", infoColor("📊"), result.Summary)
		fmt.Printf("  Confidence: %.1f%%\n", result.Confidence*100)

		// Stack trace info
		if result.StackTrace != nil {
			fmt.Printf("\n%s Stack Trace (%s)\n", infoColor("🔍"), result.StackTrace.Language)
			if result.StackTrace.Error != "" {
				fmt.Printf("  Error: %s\n", errorColor(result.StackTrace.Error))
			}
			fmt.Printf("  Frames: %d\n", len(result.StackTrace.Frames))
		}

		// Code matches table
		if len(result.CodeMatches) > 0 {
			fmt.Printf("\n%s Code Matches\n\n", successColor("✓"))

			table := tablewriter.NewWriter(os.Stdout)
			table.SetHeader([]string{"File:Line", "Function", "Match", "Confidence"})
			table.SetBorder(false)
			table.SetAutoWrapText(false)
			table.SetAlignment(tablewriter.ALIGN_LEFT)

			for _, match := range result.CodeMatches {
				fileLocation := fmt.Sprintf("%s:%d", shortenPath(match.FilePath), match.Line)
				matchType := match.MatchType
				conf := fmt.Sprintf("%.0f%%", match.Confidence*100)

				// Color code match type
				switch match.MatchType {
				case "exact":
					matchType = successColor(matchType)
				case "fuzzy":
					matchType = warningColor(matchType)
				default:
					matchType = errorColor(matchType)
				}

				table.Append([]string{
					fileLocation,
					match.Function,
					matchType,
					conf,
				})
			}

			table.Render()

			// Show code context for top match
			if len(result.CodeMatches) > 0 && result.CodeMatches[0].Confidence > 0.5 {
				topMatch := result.CodeMatches[0]
				if len(topMatch.Context) > 0 {
					fmt.Printf("\n%s Code Context (%s:%d)\n\n", infoColor("📄"), shortenPath(topMatch.FilePath), topMatch.Line)
					displayCodeContext(topMatch.Context, topMatch.Line, len(result.StackTrace.Frames))
				}
			}
		}

		// Error matches
		if len(result.ErrorMatches) > 0 {
			fmt.Printf("\n%s Error Message Matches\n\n", warningColor("⚠"))
			for _, match := range result.ErrorMatches {
				fmt.Printf("  %s:%d (%.0f%% confidence)\n",
					shortenPath(match.File),
					match.Line,
					match.Confidence*100)
				fmt.Printf("    %s\n", strings.TrimSpace(match.Content))
			}
		}
	}

	return nil
}

func displayCodeContext(context []string, targetLine, totalFrames int) {
	// Calculate the starting line number
	contextSize := len(context)
	middleIndex := contextSize / 2
	startLine := targetLine - middleIndex

	for i, line := range context {
		lineNum := startLine + i
		prefix := "  "

		// Highlight the target line
		if lineNum == targetLine {
			prefix = color.New(color.FgYellow, color.Bold).Sprint("→ ")
			line = color.New(color.Bold).Sprint(line)
		}

		fmt.Printf("%s%4d | %s\n", prefix, lineNum, line)
	}
}

func shortenPath(path string) string {
	// Shorten path for display
	if len(path) > 60 {
		return "..." + path[len(path)-57:]
	}
	return path
}

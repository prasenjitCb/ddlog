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
	"github.com/yourusername/ddlog/internal/datadog"
	"github.com/yourusername/ddlog/internal/tracer"
)

var (
	depsServiceFlag   string
	depsQueryFlag     string
	depsFromFlag      string
	depsCodePathFlag  string
	depsOutputFlag    string
	depsFormatFlag    string
	depsDepthFlag     int
	depsIncludeCode   bool
)

var depsCmd = &cobra.Command{
	Use:   "deps",
	Short: "Map service dependencies",
	Long: `Analyze service dependencies from logs and optionally from code.

This command:
- Analyzes Datadog logs to find service-to-service calls
- Optionally analyzes code to find hardcoded service references
- Builds a dependency map showing how services interact
- Supports multiple output formats including DOT for Graphviz

Examples:
  # Map dependencies for a specific service
  ddlog deps --service api-gateway --from 1h

  # Query logs and map all service dependencies
  ddlog deps --query "status:error" --from 2h

  # Include code analysis
  ddlog deps --service api --code-path ./backend --include-code

  # Output as JSON
  ddlog deps --query "service:*" --output json

  # Generate DOT format for Graphviz
  ddlog deps --service api --format dot > deps.dot
  dot -Tpng deps.dot -o deps.png

  # Generate Mermaid diagram
  ddlog deps --service api --format mermaid > diagram.md`,
	PreRunE: func(cmd *cobra.Command, args []string) error {
		return initializeClients()
	},
	RunE: runDeps,
}

func init() {
	rootCmd.AddCommand(depsCmd)

	depsCmd.Flags().StringVar(&depsServiceFlag, "service", "", "Specific service to analyze")
	depsCmd.Flags().StringVarP(&depsQueryFlag, "query", "q", "", "Query to find logs")
	depsCmd.Flags().StringVar(&depsFromFlag, "from", "1h", "Time range for logs")
	depsCmd.Flags().StringVar(&depsCodePathFlag, "code-path", "", "Path to codebase for code analysis")
	depsCmd.Flags().StringVarP(&depsOutputFlag, "output", "o", "text", "Output format (text, json)")
	depsCmd.Flags().StringVar(&depsFormatFlag, "format", "text", "Graph format (text, json, dot, mermaid)")
	depsCmd.Flags().IntVar(&depsDepthFlag, "depth", 3, "Maximum dependency depth to traverse")
	depsCmd.Flags().BoolVar(&depsIncludeCode, "include-code", false, "Include code analysis")
}

func runDeps(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	if depsServiceFlag == "" && depsQueryFlag == "" {
		return fmt.Errorf("either --service or --query must be specified")
	}

	if verboseFlag {
		fmt.Fprintf(os.Stderr, "Analyzing service dependencies...\n")
	}

	// Build query
	qb := datadog.NewQueryBuilder()

	if depsServiceFlag != "" {
		qb.WithService(depsServiceFlag)
	}

	if depsQueryFlag != "" {
		qb.WithQuery(depsQueryFlag)
	} else {
		// Default query to find service calls
		qb.WithQuery("*")
	}

	qb.WithLimit(500) // Analyze more logs for better dependency mapping

	if depsFromFlag != "" {
		from, to, err := datadog.ParseTimeRange(depsFromFlag)
		if err == nil {
			qb.WithTimeRange(from, to)
		}
	}

	req := qb.BuildRequest()

	// Search logs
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

	// Create tracer and analyze logs
	t := tracer.NewTracer(verboseFlag)

	opts := tracer.TraceOptions{
		Service:   depsServiceFlag,
		TimeRange: depsFromFlag,
		MaxDepth:  depsDepthFlag,
	}

	depMap, err := t.TraceDependencies(searchResp.Logs, opts)
	if err != nil {
		return fmt.Errorf("failed to trace dependencies: %w", err)
	}

	if verboseFlag {
		fmt.Fprintf(os.Stderr, "Found %d services and %d dependencies\n",
			len(depMap.Services), len(depMap.Edges))
	}

	// Optionally analyze code
	if depsIncludeCode && depsCodePathFlag != "" {
		if verboseFlag {
			fmt.Fprintf(os.Stderr, "Analyzing code in %s...\n", depsCodePathFlag)
		}

		walker := tracer.NewCodeWalker(depsCodePathFlag, verboseFlag)
		codeRefs, err := walker.FindServiceCalls()
		if err != nil && verboseFlag {
			fmt.Fprintf(os.Stderr, "Warning: code analysis failed: %v\n", err)
		} else if verboseFlag {
			fmt.Fprintf(os.Stderr, "Found %d service calls in code\n", len(codeRefs))
		}

		// TODO: Merge code references into dependency map
		// This would require enhancing the tracer to accept code references
	}

	// Filter by service if specified
	if depsServiceFlag != "" && depsDepthFlag > 0 {
		depMap, err = t.GetDependencies(depsServiceFlag, depsDepthFlag)
		if err != nil {
			return fmt.Errorf("failed to get dependencies: %w", err)
		}
	}

	// Output results
	switch depsFormatFlag {
	case "json":
		return outputDepsJSON(depMap)
	case "dot":
		return outputDepsDOT(depMap)
	case "mermaid":
		return outputDepsMermaid(depMap)
	case "text":
		return outputDepsText(depMap)
	default:
		return fmt.Errorf("unknown format: %s", depsFormatFlag)
	}
}

func outputDepsJSON(depMap *tracer.DependencyMap) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(depMap)
}

func outputDepsDOT(depMap *tracer.DependencyMap) error {
	builder := tracer.NewGraphBuilder(depMap)
	dot := builder.ToDOT()
	fmt.Println(dot)
	return nil
}

func outputDepsMermaid(depMap *tracer.DependencyMap) error {
	builder := tracer.NewGraphBuilder(depMap)
	mermaid := builder.ToMermaid()
	fmt.Println(mermaid)
	return nil
}

func outputDepsText(depMap *tracer.DependencyMap) error {
	// Colors
	titleColor := color.New(color.FgCyan, color.Bold).SprintFunc()
	successColor := color.New(color.FgGreen).SprintFunc()
	warningColor := color.New(color.FgYellow).SprintFunc()
	errorColor := color.New(color.FgRed).SprintFunc()
	infoColor := color.New(color.FgBlue).SprintFunc()

	// Header
	fmt.Printf("\n%s Service Dependency Map\n", titleColor("🔗"))
	fmt.Printf("Analyzed: %s\n", depMap.Analyzed.Format("2006-01-02 15:04:05"))
	fmt.Printf("Services: %d | Dependencies: %d\n", len(depMap.Services), len(depMap.Edges))
	fmt.Println(strings.Repeat("=", 80))

	// Services table
	fmt.Printf("\n%s Services\n\n", titleColor("📦"))

	table := tablewriter.NewWriter(os.Stdout)
	table.SetHeader([]string{"Service", "Type", "Endpoints", "Outbound Calls"})
	table.SetBorder(false)
	table.SetAlignment(tablewriter.ALIGN_LEFT)

	for name, service := range depMap.Services {
		typeStr := service.Type
		switch service.Type {
		case "database":
			typeStr = successColor(service.Type)
		case "redis":
			typeStr = warningColor(service.Type)
		case "kafka":
			typeStr = infoColor(service.Type)
		}

		table.Append([]string{
			name,
			typeStr,
			fmt.Sprintf("%d", len(service.Endpoints)),
			fmt.Sprintf("%d", len(service.Calls)),
		})
	}

	table.Render()

	// Dependencies table
	fmt.Printf("\n%s Dependencies\n\n", titleColor("🔀"))

	depTable := tablewriter.NewWriter(os.Stdout)
	depTable.SetHeader([]string{"From → To", "Protocol", "Calls", "Errors", "Avg Latency"})
	depTable.SetBorder(false)
	depTable.SetAlignment(tablewriter.ALIGN_LEFT)

	for _, edge := range depMap.Edges {
		// Color code based on error rate
		callsStr := fmt.Sprintf("%d", edge.CallCount)
		errorStr := fmt.Sprintf("%d", edge.ErrorCount)

		if edge.CallCount > 0 {
			errorRate := float64(edge.ErrorCount) / float64(edge.CallCount)
			if errorRate > 0.1 {
				errorStr = errorColor(errorStr)
			} else if errorRate > 0.05 {
				errorStr = warningColor(errorStr)
			} else {
				errorStr = successColor(errorStr)
			}
		}

		latencyStr := "-"
		if edge.AvgLatency > 0 {
			latencyStr = fmt.Sprintf("%.0fms", edge.AvgLatency)
			if edge.AvgLatency > 1000 {
				latencyStr = errorColor(latencyStr)
			} else if edge.AvgLatency > 500 {
				latencyStr = warningColor(latencyStr)
			}
		}

		depTable.Append([]string{
			fmt.Sprintf("%s → %s", edge.From, edge.To),
			edge.Protocol,
			callsStr,
			errorStr,
			latencyStr,
		})
	}

	depTable.Render()

	// Service details
	if len(depMap.Services) <= 10 {
		fmt.Printf("\n%s Service Details\n", titleColor("📊"))

		builder := tracer.NewGraphBuilder(depMap)
		for name := range depMap.Services {
			stats, err := builder.GetServiceStats(name)
			if err != nil {
				continue
			}

			fmt.Printf("\n%s %s [%s]\n", infoColor("•"), name, stats["type"])

			if endpoints := stats["endpoint_count"].(int); endpoints > 0 {
				fmt.Printf("  Endpoints: %d\n", endpoints)
			}

			incoming := stats["incoming_services"].([]string)
			outgoing := stats["outgoing_services"].([]string)

			if len(incoming) > 0 {
				fmt.Printf("  ← Called by: %s\n", strings.Join(incoming, ", "))
			}

			if len(outgoing) > 0 {
				fmt.Printf("  → Calls: %s\n", strings.Join(outgoing, ", "))
			}
		}
	}

	// Visualization hint
	fmt.Printf("\n%s Visualization\n", titleColor("💡"))
	fmt.Println("To generate a visual graph:")
	fmt.Printf("  ddlog deps --service %s --format dot | dot -Tpng -o deps.png\n",
		getFirstService(depMap))
	fmt.Printf("  ddlog deps --service %s --format mermaid > diagram.md\n",
		getFirstService(depMap))

	fmt.Println()
	return nil
}

func getFirstService(depMap *tracer.DependencyMap) string {
	for name := range depMap.Services {
		return name
	}
	return "service"
}

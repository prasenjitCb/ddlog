package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/fatih/color"
	"github.com/olekukonko/tablewriter"
	"github.com/spf13/cobra"
	"github.com/yourusername/ddlog/internal/analyzer"
)

var (
	correlateErrorFlag     string
	correlateCodePathFlag  string
	correlateDepthFlag     int
	correlateOutputFlag    string
	correlateASTFlag       bool
)

var correlateCmd = &cobra.Command{
	Use:   "correlate",
	Short: "Correlate error messages with code",
	Long: `Search your codebase for error messages and analyze the code that generates them.

This command:
- Searches for error messages in your codebase
- Shows the code context where errors are generated
- Optionally performs AST analysis on the functions
- Analyzes call graphs to understand error propagation

Examples:
  # Find where an error message is generated
  ddlog correlate --error "database connection failed" --code-path ./backend

  # Deep analysis with AST
  ddlog correlate --error "timeout" --code-path ./app --ast --depth 3

  # JSON output
  ddlog correlate --error "nil pointer" --code-path . --output json`,
	RunE: runCorrelate,
}

func init() {
	rootCmd.AddCommand(correlateCmd)

	correlateCmd.Flags().StringVar(&correlateErrorFlag, "error", "", "Error message to search for (required)")
	correlateCmd.Flags().StringVar(&correlateCodePathFlag, "code-path", ".", "Path to codebase")
	correlateCmd.Flags().IntVar(&correlateDepthFlag, "depth", 2, "AST analysis depth for call graphs")
	correlateCmd.Flags().StringVarP(&correlateOutputFlag, "output", "o", "table", "Output format (table, json)")
	correlateCmd.Flags().BoolVar(&correlateASTFlag, "ast", false, "Enable AST-based analysis")

	correlateCmd.MarkFlagRequired("error")
}

func runCorrelate(cmd *cobra.Command, args []string) error {
	if verboseFlag {
		fmt.Fprintf(os.Stderr, "Searching for error: %s\n", correlateErrorFlag)
	}

	// Create code searcher
	searcher := analyzer.NewCodeSearcher(correlateCodePathFlag)

	// Search for the error message
	matches, err := searcher.SearchError(correlateErrorFlag)
	if err != nil {
		return fmt.Errorf("search failed: %w", err)
	}

	if len(matches) == 0 {
		fmt.Println("No matches found for the error message")
		return nil
	}

	if verboseFlag {
		fmt.Fprintf(os.Stderr, "Found %d matches\n", len(matches))
	}

	// If AST analysis is enabled, analyze the functions
	var astResults map[string]*analyzer.FunctionInfo
	if correlateASTFlag {
		if verboseFlag {
			fmt.Fprintf(os.Stderr, "Performing AST analysis...\n")
		}

		astAnalyzer := analyzer.NewASTAnalyzer(correlateCodePathFlag)
		astResults = make(map[string]*analyzer.FunctionInfo)

		for _, match := range matches {
			// Only analyze Go files
			if !strings.HasSuffix(match.File, ".go") {
				continue
			}

			// Find the function containing this line
			funcInfo, err := astAnalyzer.FindFunctionByLine(match.File, match.Line)
			if err != nil {
				if verboseFlag {
					fmt.Fprintf(os.Stderr, "AST analysis failed for %s:%d: %v\n", match.File, match.Line, err)
				}
				continue
			}

			key := fmt.Sprintf("%s:%d", match.File, match.Line)
			astResults[key] = funcInfo
		}
	}

	// Output results
	switch correlateOutputFlag {
	case "json":
		return outputCorrelateJSON(matches, astResults)
	case "table":
		return outputCorrelateTable(matches, astResults)
	default:
		return fmt.Errorf("unknown output format: %s", correlateOutputFlag)
	}
}

func outputCorrelateJSON(matches []*analyzer.Match, astResults map[string]*analyzer.FunctionInfo) error {
	output := map[string]interface{}{
		"matches":     matches,
		"total_count": len(matches),
	}

	if len(astResults) > 0 {
		output["ast_analysis"] = astResults
	}

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(output)
}

func outputCorrelateTable(matches []*analyzer.Match, astResults map[string]*analyzer.FunctionInfo) error {
	// Colors
	titleColor := color.New(color.FgCyan, color.Bold).SprintFunc()
	successColor := color.New(color.FgGreen).SprintFunc()
	infoColor := color.New(color.FgBlue).SprintFunc()

	fmt.Printf("\n%s Error Message Correlation\n", titleColor("🔍"))
	fmt.Printf("Found %d locations where this error is generated\n", len(matches))
	fmt.Println(strings.Repeat("=", 80))

	// Summary table
	fmt.Printf("\n%s Matches\n\n", titleColor("📍"))

	table := tablewriter.NewWriter(os.Stdout)
	table.SetHeader([]string{"File:Line", "Confidence", "Context"})
	table.SetBorder(false)
	table.SetAutoWrapText(true)
	table.SetColWidth(60)
	table.SetAlignment(tablewriter.ALIGN_LEFT)

	for i, match := range matches {
		if i >= 20 { // Limit display
			fmt.Printf("\n... and %d more matches\n", len(matches)-20)
			break
		}

		location := fmt.Sprintf("%s:%d", shortenPath(match.File), match.Line)
		conf := fmt.Sprintf("%.0f%%", match.Confidence*100)
		content := strings.TrimSpace(match.Content)
		if len(content) > 60 {
			content = content[:57] + "..."
		}

		table.Append([]string{location, conf, content})
	}

	table.Render()

	// Show detailed analysis for top matches
	fmt.Printf("\n%s Detailed Analysis\n", titleColor("📄"))

	for i, match := range matches {
		if i >= 5 { // Show details for top 5
			break
		}

		fmt.Printf("\n%d. %s:%d (%.0f%% confidence)\n",
			i+1, match.File, match.Line, match.Confidence*100)

		// Show code context
		if len(match.Context) > 0 {
			fmt.Printf("\n%s Code Context:\n", infoColor("  "))
			startLine := match.Line - len(match.Context)/2
			for j, line := range match.Context {
				lineNum := startLine + j
				prefix := "  "
				if lineNum == match.Line {
					prefix = color.New(color.FgYellow, color.Bold).Sprint("→ ")
					line = color.New(color.Bold).Sprint(line)
				}
				fmt.Printf("%s%4d | %s\n", prefix, lineNum, line)
			}
		}

		// Show AST analysis if available
		key := fmt.Sprintf("%s:%d", match.File, match.Line)
		if funcInfo, ok := astResults[key]; ok {
			fmt.Printf("\n%s Function Analysis:\n", successColor("  ✓"))
			fmt.Printf("    Function: %s\n", funcInfo.Name)
			fmt.Printf("    Lines: %d-%d\n", funcInfo.StartLine, funcInfo.EndLine)

			if len(funcInfo.Parameters) > 0 {
				fmt.Printf("    Parameters: %s\n", strings.Join(funcInfo.Parameters, ", "))
			}

			if len(funcInfo.Returns) > 0 {
				fmt.Printf("    Returns: %s\n", strings.Join(funcInfo.Returns, ", "))
			}

			if len(funcInfo.Calls) > 0 {
				fmt.Printf("    Calls: %s\n", strings.Join(funcInfo.Calls[:min(5, len(funcInfo.Calls))], ", "))
				if len(funcInfo.Calls) > 5 {
					fmt.Printf("           ... and %d more\n", len(funcInfo.Calls)-5)
				}
			}
		}
	}

	fmt.Println()
	return nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/fatih/color"
	"github.com/olekukonko/tablewriter"
	"github.com/spf13/cobra"
	"github.com/yourusername/ddlog/internal/datadog"
	"github.com/yourusername/ddlog/pkg/models"
)

var (
	queryFlag   string
	fromFlag    string
	toFlag      string
	serviceFlag string
	statusFlag  string
	limitFlag   int
	outputFlag  string
)

var searchCmd = &cobra.Command{
	Use:   "search",
	Short: "Search Datadog logs",
	Long: `Search Datadog logs with flexible query options and caching.

Examples:
  # Search for errors in the last hour
  ddlog search --query "status:error" --from 1h

  # Search for specific service
  ddlog search --service api --status error --limit 50

  # Search with custom time range
  ddlog search --query "failed" --from "2024-01-01T00:00:00Z" --to "2024-01-01T23:59:59Z"`,
	PreRunE: func(cmd *cobra.Command, args []string) error {
		return initializeClients()
	},
	RunE: runSearch,
}

func init() {
	rootCmd.AddCommand(searchCmd)

	searchCmd.Flags().StringVarP(&queryFlag, "query", "q", "", "Search query string")
	searchCmd.Flags().StringVar(&fromFlag, "from", "1h", "Start time (duration like '1h' or RFC3339 timestamp)")
	searchCmd.Flags().StringVar(&toFlag, "to", "", "End time (RFC3339 timestamp, defaults to now)")
	searchCmd.Flags().StringVar(&serviceFlag, "service", "", "Filter by service name")
	searchCmd.Flags().StringVar(&statusFlag, "status", "", "Filter by status (info, warning, error, etc.)")
	searchCmd.Flags().IntVarP(&limitFlag, "limit", "l", 100, "Maximum number of results")
	searchCmd.Flags().StringVarP(&outputFlag, "output", "o", "table", "Output format (table, json)")
}

func runSearch(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	// Build query
	qb := datadog.NewQueryBuilder()

	if queryFlag != "" {
		qb.WithQuery(queryFlag)
	}

	if serviceFlag != "" {
		qb.WithService(serviceFlag)
	}

	if statusFlag != "" {
		qb.WithStatus(statusFlag)
	}

	qb.WithLimit(limitFlag)

	// Parse time range
	var from, to time.Time
	var err error

	// Parse from time
	from, to, err = datadog.ParseTimeRange(fromFlag)
	if err != nil {
		// Try parsing as RFC3339
		from, err = time.Parse(time.RFC3339, fromFlag)
		if err != nil {
			return fmt.Errorf("invalid --from time: %w", err)
		}
		to = time.Now()
	}

	// Parse to time if provided
	if toFlag != "" {
		to, err = time.Parse(time.RFC3339, toFlag)
		if err != nil {
			return fmt.Errorf("invalid --to time: %w", err)
		}
	}

	qb.WithTimeRange(from, to)

	// Build search request
	req := qb.BuildRequest()

	if verboseFlag {
		fmt.Fprintf(os.Stderr, "Query: %s\n", req.Query)
		fmt.Fprintf(os.Stderr, "Time range: %s to %s (local)\n",
			req.From.Format("2006-01-02 15:04:05 MST"),
			req.To.Format("2006-01-02 15:04:05 MST"))
		fmt.Fprintf(os.Stderr, "Time range: %s to %s (UTC)\n",
			req.From.UTC().Format("2006-01-02 15:04:05 MST"),
			req.To.UTC().Format("2006-01-02 15:04:05 MST"))
	}

	// Try cache first if enabled
	var searchResp *models.SearchResponse
	cacheKey := generateCacheKey(req)

	if cacheClient != nil {
		if verboseFlag {
			fmt.Fprintf(os.Stderr, "Checking cache for key: %s\n", cacheKey)
		}

		entry, err := cacheClient.Get(ctx, cacheKey)
		if err == nil && entry != nil {
			// Cache hit
			if verboseFlag {
				fmt.Fprintf(os.Stderr, "Cache hit!\n")
			}

			if err := json.Unmarshal(entry.Value, &searchResp); err == nil {
				return outputResults(searchResp)
			}
		}

		if verboseFlag {
			fmt.Fprintf(os.Stderr, "Cache miss, fetching from Datadog...\n")
		}
	}

	// Cache miss or disabled, fetch from Datadog
	searchResp, err = ddClient.SearchLogs(ctx, req)
	if err != nil {
		return fmt.Errorf("failed to search logs: %w", err)
	}

	// Cache the results if cache is enabled
	if cacheClient != nil {
		data, err := json.Marshal(searchResp)
		if err == nil {
			if err := cacheClient.Set(ctx, cacheKey, data, cfg.Cache.TTL); err != nil && verboseFlag {
				fmt.Fprintf(os.Stderr, "Warning: failed to cache results: %v\n", err)
			}
		}
	}

	return outputResults(searchResp)
}

func outputResults(resp *models.SearchResponse) error {
	if len(resp.Logs) == 0 {
		fmt.Println("No logs found")
		return nil
	}

	switch outputFlag {
	case "json":
		return outputJSON(resp)
	case "table":
		return outputTable(resp)
	default:
		return fmt.Errorf("unknown output format: %s", outputFlag)
	}
}

func outputJSON(resp *models.SearchResponse) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(resp)
}

func outputTable(resp *models.SearchResponse) error {
	// Color setup
	errorColor := color.New(color.FgRed).SprintFunc()
	warningColor := color.New(color.FgYellow).SprintFunc()
	infoColor := color.New(color.FgGreen).SprintFunc()

	table := tablewriter.NewWriter(os.Stdout)
	table.SetHeader([]string{"Timestamp", "Service", "Status", "Message"})
	table.SetBorder(false)
	table.SetAutoWrapText(true)
	table.SetAutoFormatHeaders(true)
	table.SetHeaderAlignment(tablewriter.ALIGN_LEFT)
	table.SetAlignment(tablewriter.ALIGN_LEFT)
	table.SetCenterSeparator("")
	table.SetColumnSeparator("")
	table.SetRowSeparator("")
	table.SetHeaderLine(false)
	table.SetTablePadding("\t")
	table.SetNoWhiteSpace(true)

	for _, log := range resp.Logs {
		// Color status based on severity
		status := log.Status
		switch status {
		case "error", "critical", "emergency":
			status = errorColor(status)
		case "warning", "warn":
			status = warningColor(status)
		default:
			status = infoColor(status)
		}

		// Truncate message if too long
		message := log.Message
		if len(message) > 100 {
			message = message[:97] + "..."
		}

		table.Append([]string{
			log.Timestamp.Format("2006-01-02 15:04:05"),
			log.Service,
			status,
			message,
		})
	}

	table.Render()

	// Print summary
	fmt.Printf("\nTotal logs: %d\n", len(resp.Logs))

	return nil
}

func generateCacheKey(req *datadog.SearchRequest) string {
	// Round timestamps to nearest minute to improve cache hit rate
	// This ensures queries within the same minute share the same cache key
	fromRounded := req.From.Truncate(time.Minute)
	toRounded := req.To.Truncate(time.Minute)

	// Create a unique key from the request parameters
	key := fmt.Sprintf("%s|%s|%s|%d", req.Query, fromRounded.Format(time.RFC3339), toRounded.Format(time.RFC3339), req.Limit)
	h := sha256.New()
	h.Write([]byte(key))
	return hex.EncodeToString(h.Sum(nil))
}

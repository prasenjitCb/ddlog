package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fatih/color"
	"github.com/olekukonko/tablewriter"
	"github.com/spf13/cobra"
	"github.com/yourusername/ddlog/internal/git"
	"github.com/yourusername/ddlog/pkg/config"
)

var (
	cacheOlderThanFlag string
	cacheMaxSizeFlag   int64
	cacheDryRunFlag    bool
)

var cacheCmd = &cobra.Command{
	Use:   "cache",
	Short: "Manage cache",
	Long: `Manage ddlog cache including log queries and cloned repositories.

Subcommands:
- stats: Show cache statistics
- clear: Clear all cache
- prune: Remove old or large cache entries
- list: List cached repositories`,
}

var cacheStatsCmd = &cobra.Command{
	Use:   "stats",
	Short: "Show cache statistics",
	Long:  `Display statistics about the ddlog cache including size and entry counts.`,
	RunE:  runCacheStats,
}

var cacheClearCmd = &cobra.Command{
	Use:   "clear",
	Short: "Clear all cache",
	Long:  `Remove all cached data including log queries and cloned repositories.`,
	RunE:  runCacheClear,
}

var cachePruneCmd = &cobra.Command{
	Use:   "prune",
	Short: "Prune old cache entries",
	Long: `Remove old or large cache entries based on age or size constraints.

Examples:
  # Remove repos older than 7 days
  ddlog cache prune --older-than 7d

  # Remove if total size exceeds 1GB
  ddlog cache prune --max-size 1073741824

  # Dry run to see what would be removed
  ddlog cache prune --older-than 7d --dry-run`,
	RunE: runCachePrune,
}

var cacheListCmd = &cobra.Command{
	Use:   "list",
	Short: "List cached repositories",
	Long:  `Display all cached git repositories with their metadata.`,
	RunE:  runCacheList,
}

func init() {
	rootCmd.AddCommand(cacheCmd)

	// Add subcommands
	cacheCmd.AddCommand(cacheStatsCmd)
	cacheCmd.AddCommand(cacheClearCmd)
	cacheCmd.AddCommand(cachePruneCmd)
	cacheCmd.AddCommand(cacheListCmd)

	// Prune flags
	cachePruneCmd.Flags().StringVar(&cacheOlderThanFlag, "older-than", "", "Remove entries older than this duration (e.g., 7d, 24h)")
	cachePruneCmd.Flags().Int64Var(&cacheMaxSizeFlag, "max-size", 0, "Remove entries if total size exceeds this (bytes)")
	cachePruneCmd.Flags().BoolVar(&cacheDryRunFlag, "dry-run", false, "Show what would be removed without actually removing")
}

func runCacheStats(cmd *cobra.Command, args []string) error {
	// Get cache directory
	cacheDir, err := config.GetCacheDir()
	if err != nil {
		return fmt.Errorf("failed to get cache directory: %w", err)
	}

	// Colors
	titleColor := color.New(color.FgCyan, color.Bold).SprintFunc()

	fmt.Printf("\n%s Cache Statistics\n", titleColor("📊"))
	fmt.Println(strings.Repeat("=", 80))

	// Cache directory info
	fmt.Printf("\n%s Location\n", titleColor("📁"))
	fmt.Printf("  %s\n", cacheDir)

	// Calculate total size
	var totalSize int64
	var fileCount int
	var dirCount int

	err = filepath.Walk(cacheDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			dirCount++
		} else {
			fileCount++
			totalSize += info.Size()
		}
		return nil
	})

	if err == nil {
		fmt.Printf("\n%s Size\n", titleColor("💾"))
		fmt.Printf("  Total: %s\n", formatBytes(totalSize))
		fmt.Printf("  Files: %d\n", fileCount)
		fmt.Printf("  Directories: %d\n", dirCount)
	}

	// Git repository cache stats
	gitClient, err := git.NewClient(cacheDir, false)
	if err == nil {
		repos, err := gitClient.ListCached()
		if err == nil && len(repos) > 0 {
			fmt.Printf("\n%s Cached Repositories\n", titleColor("🔗"))
			fmt.Printf("  Count: %d\n", len(repos))

			var repoSize int64
			for _, repo := range repos {
				repoSize += repo.SizeBytes
			}
			fmt.Printf("  Total Size: %s\n", formatBytes(repoSize))

			// Show oldest and newest
			if len(repos) > 0 {
				oldest := repos[0]
				newest := repos[0]
				for _, repo := range repos {
					if repo.CachedAt.Before(oldest.CachedAt) {
						oldest = repo
					}
					if repo.CachedAt.After(newest.CachedAt) {
						newest = repo
					}
				}
				fmt.Printf("  Oldest: %s (%s)\n",
					oldest.URL, formatDuration(time.Since(oldest.CachedAt)))
				fmt.Printf("  Newest: %s (%s)\n",
					newest.URL, formatDuration(time.Since(newest.CachedAt)))
			}
		}
	}

	fmt.Println()
	return nil
}

func runCacheClear(cmd *cobra.Command, args []string) error {
	// Get cache directory
	cacheDir, err := config.GetCacheDir()
	if err != nil {
		return fmt.Errorf("failed to get cache directory: %w", err)
	}

	fmt.Printf("Clearing cache at %s...\n", cacheDir)

	// Remove all contents
	err = os.RemoveAll(cacheDir)
	if err != nil {
		return fmt.Errorf("failed to clear cache: %w", err)
	}

	// Recreate directory
	err = os.MkdirAll(cacheDir, 0755)
	if err != nil {
		return fmt.Errorf("failed to recreate cache directory: %w", err)
	}

	fmt.Println("Cache cleared successfully")
	return nil
}

func runCachePrune(cmd *cobra.Command, args []string) error {
	if err := initializeClients(); err != nil {
		return err
	}

	// Parse duration if provided
	var olderThan time.Duration
	if cacheOlderThanFlag != "" {
		var err error
		olderThan, err = parseDuration(cacheOlderThanFlag)
		if err != nil {
			return fmt.Errorf("invalid duration: %w", err)
		}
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

	// Cleanup options
	opts := git.CleanupOptions{
		OlderThan: olderThan,
		MaxSize:   cacheMaxSizeFlag,
		DryRun:    cacheDryRunFlag,
	}

	if cacheDryRunFlag {
		fmt.Println("Dry run - no files will be removed")
	}

	removed, err := gitClient.Cleanup(opts)
	if err != nil {
		return fmt.Errorf("cleanup failed: %w", err)
	}

	if len(removed) == 0 {
		fmt.Println("No cache entries to remove")
	} else {
		if cacheDryRunFlag {
			fmt.Printf("Would remove %d cache entries:\n", len(removed))
		} else {
			fmt.Printf("Removed %d cache entries:\n", len(removed))
		}
		for _, path := range removed {
			fmt.Printf("  - %s\n", path)
		}
	}

	return nil
}

func runCacheList(cmd *cobra.Command, args []string) error {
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

	repos, err := gitClient.ListCached()
	if err != nil {
		return fmt.Errorf("failed to list repositories: %w", err)
	}

	if len(repos) == 0 {
		fmt.Println("No cached repositories")
		return nil
	}

	// Colors
	titleColor := color.New(color.FgCyan, color.Bold).SprintFunc()

	fmt.Printf("\n%s Cached Repositories (%d)\n", titleColor("🔗"), len(repos))
	fmt.Println(strings.Repeat("=", 80))

	// Create table
	table := tablewriter.NewWriter(os.Stdout)
	table.SetHeader([]string{"URL", "Branch", "Size", "Cached", "Last Used"})
	table.SetBorder(false)
	table.SetAutoWrapText(false)
	table.SetAlignment(tablewriter.ALIGN_LEFT)

	for _, repo := range repos {
		url := repo.URL
		if len(url) > 40 {
			url = url[:37] + "..."
		}

		cachedAgo := formatDuration(time.Since(repo.CachedAt))
		lastUsedAgo := formatDuration(time.Since(repo.LastUsed))

		table.Append([]string{
			url,
			repo.Branch,
			formatBytes(repo.SizeBytes),
			cachedAgo,
			lastUsedAgo,
		})
	}

	table.Render()
	fmt.Println()

	return nil
}

// Helper functions
func formatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

func formatDuration(d time.Duration) string {
	if d < time.Minute {
		return "just now"
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	}
	days := int(d.Hours() / 24)
	if days == 1 {
		return "1 day ago"
	}
	return fmt.Sprintf("%d days ago", days)
}

func parseDuration(s string) (time.Duration, error) {
	// Support common formats like "7d", "24h", "30m"
	if len(s) < 2 {
		return 0, fmt.Errorf("invalid duration format")
	}

	unit := s[len(s)-1]
	value := s[:len(s)-1]

	var multiplier time.Duration
	switch unit {
	case 'd':
		multiplier = 24 * time.Hour
	case 'h':
		multiplier = time.Hour
	case 'm':
		multiplier = time.Minute
	case 's':
		multiplier = time.Second
	default:
		// Try parsing as standard Go duration
		return time.ParseDuration(s)
	}

	var count int
	_, err := fmt.Sscanf(value, "%d", &count)
	if err != nil {
		return 0, fmt.Errorf("invalid duration value: %w", err)
	}

	return time.Duration(count) * multiplier, nil
}

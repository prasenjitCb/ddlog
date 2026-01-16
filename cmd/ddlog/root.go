package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"
	"github.com/yourusername/ddlog/internal/cache"
	"github.com/yourusername/ddlog/internal/datadog"
	"github.com/yourusername/ddlog/pkg/config"
)

var (
	cfg           *config.Config
	ddClient      *datadog.Client
	cacheClient   cache.Cache
	verboseFlag   bool
	noCache       bool
)

// rootCmd represents the base command
var rootCmd = &cobra.Command{
	Use:   "ddlog",
	Short: "Datadog log analysis CLI with Claude AI integration",
	Long: `ddlog is a powerful CLI tool for analyzing Datadog logs with Claude AI.

Features:
- Search and filter Datadog logs
- AI-powered root cause analysis
- Stack trace parsing and code correlation
- Multi-service dependency mapping
- Local file caching for performance`,
	Version: "0.1.0",
}

// Execute runs the root command
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	// Global flags
	rootCmd.PersistentFlags().BoolVarP(&verboseFlag, "verbose", "v", false, "Enable verbose output")
	rootCmd.PersistentFlags().BoolVar(&noCache, "no-cache", false, "Disable caching")
}

// initializeClients initializes Datadog and cache clients
func initializeClients() error {
	// Load configuration
	var err error
	cfg, err = config.Load()
	if err != nil {
		return fmt.Errorf("failed to load configuration: %w", err)
	}

	// Set verbose mode
	cfg.Verbose = verboseFlag

	// Initialize Datadog client
	if err := cfg.Validate(); err != nil {
		return err
	}

	ddClient, err = datadog.NewClient(cfg.Datadog.APIKey, cfg.Datadog.AppKey, cfg.Datadog.Site)
	if err != nil {
		return fmt.Errorf("failed to initialize Datadog client: %w", err)
	}

	// Initialize cache if enabled
	if !noCache && cfg.Cache.Enabled {
		cacheDir, err := config.GetCacheDir()
		if err != nil {
			return fmt.Errorf("failed to get cache directory: %w", err)
		}

		cacheClient, err = cache.NewDiskCache(cacheDir, cfg.Cache.TTL)
		if err != nil {
			return fmt.Errorf("failed to initialize cache: %w", err)
		}

		// Start TTL manager in background
		ttlMgr := cache.NewTTLManager(cacheClient, 10*time.Minute)
		go ttlMgr.Start(context.Background())
	}

	return nil
}

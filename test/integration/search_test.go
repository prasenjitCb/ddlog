package integration

import (
	"context"
	"os"
	"testing"

	"github.com/yourusername/ddlog/internal/datadog"
	"github.com/yourusername/ddlog/pkg/config"
	"github.com/yourusername/ddlog/test/integration/testutil"
)

func TestSearchCommand(t *testing.T) {
	// Setup mock Datadog server
	mockDD := testutil.MockDatadogServer()
	defer mockDD.Close()

	// Create temp cache directory
	tmpDir, err := os.MkdirTemp("", "ddlog-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create configuration
	cfg := &config.Config{
		Datadog: config.DatadogConfig{
			APIKey: "test-api-key",
			AppKey: "test-app-key",
			Site:   "datadoghq.com",
		},
		Cache: config.CacheConfig{
			Dir:     tmpDir,
			Enabled: true,
		},
	}

	// Create Datadog client pointed at mock server
	ddClient, err := datadog.NewClient(cfg.Datadog.APIKey, cfg.Datadog.AppKey, cfg.Datadog.Site)
	if err != nil {
		t.Fatalf("Failed to create Datadog client: %v", err)
	}
	ddClient.SetHost(mockDD.URL)

	ctx := context.Background()

	t.Run("SearchLogs", func(t *testing.T) {
		// Build search request
		qb := datadog.NewQueryBuilder().
			WithQuery("status:error").
			WithLimit(10)

		req := qb.BuildRequest()

		// Search logs
		resp, err := ddClient.SearchLogs(ctx, req)
		if err != nil {
			t.Fatalf("SearchLogs failed: %v", err)
		}

		// Validate response
		if len(resp.Logs) == 0 {
			t.Error("Expected logs in response, got none")
		}

		if len(resp.Logs) != 2 {
			t.Errorf("Expected 2 logs, got %d", len(resp.Logs))
		}

		// Validate first log
		log := resp.Logs[0]
		if log.ID != "log-1" {
			t.Errorf("Expected log ID 'log-1', got '%s'", log.ID)
		}

		if log.Status != "error" {
			t.Errorf("Expected status 'error', got '%s'", log.Status)
		}

		if log.Service != "api" {
			t.Errorf("Expected service 'api', got '%s'", log.Service)
		}

		if log.Message != "Error connecting to database" {
			t.Errorf("Unexpected message: %s", log.Message)
		}

		// Validate tags
		if len(log.Tags) != 2 {
			t.Errorf("Expected 2 tags, got %d", len(log.Tags))
		}
	})


	t.Run("SearchLogsUnauthorized", func(t *testing.T) {
		// Create client with invalid credentials
		invalidClient, err := datadog.NewClient("", "", "datadoghq.com")
		if err == nil {
			t.Fatal("Expected error with empty credentials")
		}

		// Use valid credentials but test unauthorized response
		invalidClient, err = datadog.NewClient("invalid-key", "invalid-app", "datadoghq.com")
		if err != nil {
			t.Fatalf("Failed to create client: %v", err)
		}
		invalidClient.SetHost(mockDD.URL)

		// Try to search - should fail
		qb := datadog.NewQueryBuilder().
			WithQuery("status:error").
			WithLimit(10)

		req := qb.BuildRequest()

		_, err = invalidClient.SearchLogs(ctx, req)
		if err == nil {
			t.Error("Expected authentication error, got nil")
		}
	})

	t.Run("QueryBuilder", func(t *testing.T) {
		// Test query builder with multiple filters
		qb := datadog.NewQueryBuilder().
			WithQuery("status:error").
			WithService("api").
			WithLimit(50)

		req := qb.BuildRequest()

		// Validate query contains service filter
		if req.Query == "" {
			t.Error("Expected query to be set")
		}

		// Validate limit
		if req.Limit != 50 {
			t.Errorf("Expected limit 50, got %d", req.Limit)
		}
	})

	t.Run("TimeRangeParser", func(t *testing.T) {
		// Test parsing relative time ranges
		from, to, err := datadog.ParseTimeRange("1h")
		if err != nil {
			t.Fatalf("ParseTimeRange failed: %v", err)
		}

		if from.IsZero() || to.IsZero() {
			t.Error("Expected non-zero time values")
		}

		if !from.Before(to) {
			t.Error("Expected 'from' to be before 'to'")
		}

		// Test parsing absolute timestamps
		from2, to2, err := datadog.ParseTimeRange("2024-01-01T00:00:00Z")
		if err != nil {
			t.Fatalf("ParseTimeRange with RFC3339 failed: %v", err)
		}

		if from2.IsZero() || to2.IsZero() {
			t.Error("Expected non-zero time values")
		}
	})
}

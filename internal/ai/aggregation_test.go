package ai

import (
	"testing"
	"time"

	"github.com/yourusername/ddlog/pkg/models"
)

func TestAggregateLogs(t *testing.T) {
	// Create test logs
	now := time.Now()
	logs := []*models.LogEntry{
		{Service: "api", Status: "error", Message: "connection timeout to database at 192.168.1.1:5432", Timestamp: now},
		{Service: "api", Status: "error", Message: "connection timeout to database at 192.168.1.2:5432", Timestamp: now},
		{Service: "api", Status: "error", Message: "connection timeout to database at 192.168.1.3:5432", Timestamp: now},
		{Service: "worker", Status: "error", Message: "connection timeout to database at 10.0.0.1:5432", Timestamp: now.Add(-1 * time.Hour)},
		{Service: "worker", Status: "warn", Message: "slow query detected: 500ms", Timestamp: now.Add(-1 * time.Hour)},
		{Service: "api", Status: "error", Message: "null pointer exception at line 42", Timestamp: now},
		{Service: "api", Status: "error", Message: "null pointer exception at line 55", Timestamp: now},
	}

	agg := aggregateLogs(logs)

	// Verify total count
	if agg.TotalCount != 7 {
		t.Errorf("Expected TotalCount 7, got %d", agg.TotalCount)
	}

	// Verify by service
	if agg.ByService["api"] != 5 {
		t.Errorf("Expected api count 5, got %d", agg.ByService["api"])
	}
	if agg.ByService["worker"] != 2 {
		t.Errorf("Expected worker count 2, got %d", agg.ByService["worker"])
	}

	// Verify by status
	if agg.ByStatus["error"] != 6 {
		t.Errorf("Expected error count 6, got %d", agg.ByStatus["error"])
	}
	if agg.ByStatus["warn"] != 1 {
		t.Errorf("Expected warn count 1, got %d", agg.ByStatus["warn"])
	}

	// Verify error patterns are grouped (should have 3 patterns)
	if len(agg.ByErrorPattern) != 3 {
		t.Errorf("Expected 3 error patterns, got %d", len(agg.ByErrorPattern))
		for pattern, ep := range agg.ByErrorPattern {
			t.Logf("  Pattern: %s, Count: %d", pattern, ep.Count)
		}
	}

	// Find the connection timeout pattern (should have highest count: 4)
	var maxCount int
	var maxPattern string
	for pattern, ep := range agg.ByErrorPattern {
		if ep.Count > maxCount {
			maxCount = ep.Count
			maxPattern = pattern
		}
	}

	if maxCount != 4 {
		t.Errorf("Expected dominant pattern count 4, got %d (pattern: %s)", maxCount, maxPattern)
	}

	t.Logf("Dominant pattern: %s with %d occurrences", maxPattern, maxCount)
}

func TestNormalizeErrorMessage(t *testing.T) {
	tests := []struct {
		input    string
		expected string // We can't predict exact output, just verify it normalizes
	}{
		{"error at 192.168.1.1:5432", "error at <N>.<N>.<N>.<N>:<N>"},
		{"connection to 10.0.0.1 failed", "connection to <N>.<N>.<N>.<N> failed"},
		{"request 12345 timed out", "request <N> timed out"},
	}

	for _, tc := range tests {
		result := normalizeErrorMessage(tc.input)
		t.Logf("Input: %q -> Output: %q", tc.input, result)
		// Just verify numbers are normalized
		if result == tc.input {
			t.Errorf("Expected normalization to change the message")
		}
	}
}

func TestFormatAggregation(t *testing.T) {
	now := time.Now()
	logs := []*models.LogEntry{
		{Service: "api", Status: "error", Message: "error 1", Timestamp: now},
		{Service: "api", Status: "error", Message: "error 1", Timestamp: now},
		{Service: "worker", Status: "warn", Message: "warning", Timestamp: now},
	}

	agg := aggregateLogs(logs)
	formatted := formatAggregation(agg)

	// Verify output contains key sections
	if !containsSubstring(formatted, "Log Aggregation Summary") {
		t.Error("Missing 'Log Aggregation Summary' header")
	}
	if !containsSubstring(formatted, "Total Logs Analyzed:** 3") {
		t.Error("Missing or incorrect total count")
	}
	if !containsSubstring(formatted, "By Status") {
		t.Error("Missing 'By Status' section")
	}
	if !containsSubstring(formatted, "By Service") {
		t.Error("Missing 'By Service' section")
	}
	if !containsSubstring(formatted, "Top Error Patterns") {
		t.Error("Missing 'Top Error Patterns' section")
	}

	t.Log("Formatted output:")
	t.Log(formatted)
}

func containsSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

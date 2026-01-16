package tracer

import (
	"strings"
	"testing"
	"time"
)

func TestGraphBuilder_ToDOT(t *testing.T) {
	// Create a simple dependency map
	depMap := &DependencyMap{
		Services: map[string]*ServiceNode{
			"api": {
				Name:      "api",
				Type:      "service",
				Endpoints: []string{"/users", "/orders"},
				Calls:     make([]*ServiceCall, 0),
				Metadata:  make(map[string]string),
				FirstSeen: time.Now(),
				LastSeen:  time.Now(),
			},
			"database": {
				Name:      "database",
				Type:      "database",
				Endpoints: []string{"users", "orders"},
				Calls:     make([]*ServiceCall, 0),
				Metadata:  make(map[string]string),
				FirstSeen: time.Now(),
				LastSeen:  time.Now(),
			},
		},
		Edges: []*ServiceEdge{
			{
				From:       "api",
				To:         "database",
				CallCount:  100,
				ErrorCount: 5,
				AvgLatency: 50.5,
				Protocol:   "sql",
			},
		},
		Analyzed: time.Now(),
	}

	builder := NewGraphBuilder(depMap)

	// Test DOT output
	dot := builder.ToDOT()
	if !strings.Contains(dot, "digraph dependencies") {
		t.Error("DOT output should contain digraph declaration")
	}
	if !strings.Contains(dot, `"api"`) {
		t.Error("DOT output should contain api node")
	}
	if !strings.Contains(dot, `"database"`) {
		t.Error("DOT output should contain database node")
	}
	if !strings.Contains(dot, `"api" -> "database"`) {
		t.Error("DOT output should contain edge from api to database")
	}

	// Test Mermaid output
	mermaid := builder.ToMermaid()
	if !strings.Contains(mermaid, "graph LR") {
		t.Error("Mermaid output should contain graph declaration")
	}

	// Test JSON output
	jsonStr, err := builder.ToJSON()
	if err != nil {
		t.Errorf("ToJSON failed: %v", err)
	}
	if !strings.Contains(jsonStr, "nodes") {
		t.Error("JSON output should contain nodes")
	}
	if !strings.Contains(jsonStr, "edges") {
		t.Error("JSON output should contain edges")
	}

	// Test text output
	text := builder.ToText()
	if !strings.Contains(text, "Service Dependency Map") {
		t.Error("Text output should contain title")
	}
	if !strings.Contains(text, "api") {
		t.Error("Text output should contain api service")
	}

	// Test service stats
	stats, err := builder.GetServiceStats("api")
	if err != nil {
		t.Errorf("GetServiceStats failed: %v", err)
	}
	if stats["name"] != "api" {
		t.Error("Stats should contain correct service name")
	}
	if stats["endpoint_count"] != 2 {
		t.Errorf("Expected 2 endpoints, got %v", stats["endpoint_count"])
	}
}

func TestSanitizeID(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"api-service", "api_service"},
		{"api.service.com", "api_service_com"},
		{"api:8080", "api_8080"},
		{"simple", "simple"},
	}

	for _, test := range tests {
		result := sanitizeID(test.input)
		if result != test.expected {
			t.Errorf("sanitizeID(%s) = %s, expected %s", test.input, result, test.expected)
		}
	}
}

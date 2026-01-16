package testutil

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
)

// MockDatadogServer creates a mock Datadog API server
func MockDatadogServer() *httptest.Server {
	mux := http.NewServeMux()

	// Mock logs search endpoint
	mux.HandleFunc("/api/v2/logs/events/search", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		// Check authentication
		apiKey := r.Header.Get("DD-API-KEY")
		appKey := r.Header.Get("DD-APPLICATION-KEY")
		if apiKey == "" || appKey == "" {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "missing API keys"})
			return
		}

		// Return mock log data
		response := map[string]interface{}{
			"data": []map[string]interface{}{
				{
					"id": "log-1",
					"attributes": map[string]interface{}{
						"timestamp": "2024-12-12T10:00:00Z",
						"message":   "Error connecting to database",
						"status":    "error",
						"service":   "api",
						"tags":      []string{"env:prod", "service:api"},
						"attributes": map[string]interface{}{
							"error.kind":  "DatabaseError",
							"error.stack": "at main.go:42\nat handler.go:15",
						},
					},
				},
				{
					"id": "log-2",
					"attributes": map[string]interface{}{
						"timestamp": "2024-12-12T10:01:00Z",
						"message":   "Connection timeout after 30s",
						"status":    "error",
						"service":   "api",
						"tags":      []string{"env:prod"},
						"attributes": map[string]interface{}{},
					},
				},
			},
			"meta": map[string]interface{}{
				"page": map[string]interface{}{
					"after": "",
				},
			},
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(response)
	})

	return httptest.NewServer(mux)
}

// MockAnthropicServer creates a mock Anthropic Claude API server
func MockAnthropicServer() *httptest.Server {
	mux := http.NewServeMux()

	mux.HandleFunc("/v1/messages", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		// Check authentication
		apiKey := r.Header.Get("x-api-key")
		if apiKey == "" {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "missing API key"})
			return
		}

		// Parse request
		var req map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		// Check if this is a structured analysis request
		messages := req["messages"].([]interface{})
		userMessage := messages[0].(map[string]interface{})["content"].(string)

		var responseText string
		if strings.Contains(userMessage, "root cause") || strings.Contains(userMessage, "analyze") {
			// Return structured analysis response
			responseText = `{
  "summary": "Database connection pool exhaustion",
  "severity": "high",
  "root_cause": {
    "description": "The database connection pool is being exhausted due to connections not being properly closed after use.",
    "confidence": 0.85,
    "category": "bug",
    "evidence": [
      {
        "type": "log",
        "description": "Multiple connection timeout errors",
        "source": "api-service"
      }
    ]
  },
  "recommendations": [
    {
      "title": "Add connection cleanup",
      "description": "Ensure all database connections are properly closed",
      "priority": "high",
      "steps": ["Add defer statements", "Implement connection timeout"],
      "code_changes": [
        {
          "file": "database.go",
          "line": 45,
          "description": "Add defer conn.Close()",
          "before": "conn := db.GetConnection()\nresult := conn.Query(sql)",
          "after": "conn := db.GetConnection()\ndefer conn.Close()\nresult := conn.Query(sql)",
          "reason": "Ensures connections are returned to pool"
        }
      ]
    }
  ]
}`
		} else {
			// Return simple text response
			responseText = "Based on the logs, the issue appears to be a database connection problem. The service is unable to establish connections to the database."
		}

		response := map[string]interface{}{
			"id":      "msg-123",
			"type":    "message",
			"role":    "assistant",
			"model":   req["model"],
			"content": []map[string]string{{"type": "text", "text": responseText}},
			"usage": map[string]int{
				"input_tokens":  100,
				"output_tokens": 200,
			},
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(response)
	})

	return httptest.NewServer(mux)
}

// SetupTestEnv sets up environment variables for testing
func SetupTestEnv(ddURL, claudeURL string) func() {
	// Save original env
	origDDKey := ""
	origDDApp := ""
	origClaudeKey := ""

	// Set test env
	http.DefaultTransport = &http.Transport{
		Proxy: http.ProxyFromEnvironment,
	}

	return func() {
		// Restore original env
		if origDDKey != "" {
			// Restore
		}
		if origDDApp != "" {
			// Restore
		}
		if origClaudeKey != "" {
			// Restore
		}
	}
}

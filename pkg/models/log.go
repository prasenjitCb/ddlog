package models

import "time"

// LogEntry represents a Datadog log entry
type LogEntry struct {
	ID         string                 `json:"id"`
	Timestamp  time.Time              `json:"timestamp"`
	Service    string                 `json:"service"`
	Message    string                 `json:"message"`
	Status     string                 `json:"status"`
	Host       string                 `json:"host"`
	Source     string                 `json:"source"`
	StackTrace string                 `json:"stack_trace,omitempty"`
	Attributes map[string]interface{} `json:"attributes"`
	Tags       []string               `json:"tags"`
}

// SearchResponse represents a response from Datadog logs search
type SearchResponse struct {
	Logs   []*LogEntry `json:"logs"`
	NextID string      `json:"next_id,omitempty"`
	Status string      `json:"status"`
}

// HasError checks if the log entry represents an error
func (l *LogEntry) HasError() bool {
	return l.Status == "error" || l.Status == "critical" || l.Status == "emergency"
}

// HasStackTrace checks if the log entry contains a stack trace
func (l *LogEntry) HasStackTrace() bool {
	return l.StackTrace != ""
}

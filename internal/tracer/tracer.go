package tracer

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/yourusername/ddlog/pkg/models"
)

// Tracer analyzes logs to extract service dependencies
type Tracer struct {
	depMap    *DependencyMap
	patterns  []*CallPattern
	verbose   bool
}

// CallPattern defines a regex pattern for detecting service calls
type CallPattern struct {
	Name     string
	Protocol string
	Regex    *regexp.Regexp
	Extract  func(matches []string) *ServiceCall
}

// NewTracer creates a new dependency tracer
func NewTracer(verbose bool) *Tracer {
	t := &Tracer{
		depMap: &DependencyMap{
			Services: make(map[string]*ServiceNode),
			Edges:    make([]*ServiceEdge, 0),
			Analyzed: time.Now(),
		},
		patterns: make([]*CallPattern, 0),
		verbose:  verbose,
	}

	t.initializePatterns()
	return t
}

// initializePatterns sets up regex patterns for detecting service calls
func (t *Tracer) initializePatterns() {
	// HTTP call patterns
	t.patterns = append(t.patterns, &CallPattern{
		Name:     "http_call",
		Protocol: "http",
		Regex:    regexp.MustCompile(`(?i)(GET|POST|PUT|DELETE|PATCH)\s+(?:https?://)?([a-zA-Z0-9\-\.]+)(:\d+)?(/[^\s]*)?`),
		Extract: func(matches []string) *ServiceCall {
			if len(matches) < 3 {
				return nil
			}
			return &ServiceCall{
				Method:   strings.ToUpper(matches[1]),
				ToService: matches[2],
				Endpoint: matches[4],
				Protocol: "http",
			}
		},
	})

	// gRPC call patterns
	t.patterns = append(t.patterns, &CallPattern{
		Name:     "grpc_call",
		Protocol: "grpc",
		Regex:    regexp.MustCompile(`(?i)grpc.*?([a-zA-Z0-9\-\.]+):(\d+).*?/([a-zA-Z0-9\.]+/[a-zA-Z0-9]+)`),
		Extract: func(matches []string) *ServiceCall {
			if len(matches) < 4 {
				return nil
			}
			return &ServiceCall{
				Method:   "RPC",
				ToService: matches[1],
				Endpoint: matches[3],
				Protocol: "grpc",
			}
		},
	})

	// Kafka/message queue patterns
	t.patterns = append(t.patterns, &CallPattern{
		Name:     "kafka_publish",
		Protocol: "kafka",
		Regex:    regexp.MustCompile(`(?i)(?:publish|send|produce).*?topic[:\s]+([a-zA-Z0-9\-_\.]+)`),
		Extract: func(matches []string) *ServiceCall {
			if len(matches) < 2 {
				return nil
			}
			return &ServiceCall{
				Method:   "PUBLISH",
				ToService: "kafka",
				Endpoint: matches[1],
				Protocol: "kafka",
			}
		},
	})

	t.patterns = append(t.patterns, &CallPattern{
		Name:     "kafka_consume",
		Protocol: "kafka",
		Regex:    regexp.MustCompile(`(?i)(?:consume|receive|subscribe).*?topic[:\s]+([a-zA-Z0-9\-_\.]+)`),
		Extract: func(matches []string) *ServiceCall {
			if len(matches) < 2 {
				return nil
			}
			return &ServiceCall{
				Method:   "CONSUME",
				ToService: "kafka",
				Endpoint: matches[1],
				Protocol: "kafka",
			}
		},
	})

	// Database call patterns
	t.patterns = append(t.patterns, &CallPattern{
		Name:     "db_query",
		Protocol: "database",
		Regex:    regexp.MustCompile(`(?i)(SELECT|INSERT|UPDATE|DELETE).*?FROM\s+([a-zA-Z0-9_\.]+)`),
		Extract: func(matches []string) *ServiceCall {
			if len(matches) < 3 {
				return nil
			}
			return &ServiceCall{
				Method:   strings.ToUpper(matches[1]),
				ToService: "database",
				Endpoint: matches[2],
				Protocol: "sql",
			}
		},
	})

	// Redis/cache patterns
	t.patterns = append(t.patterns, &CallPattern{
		Name:     "redis_call",
		Protocol: "redis",
		Regex:    regexp.MustCompile(`(?i)redis.*?(GET|SET|DEL|HGET|HSET)\s+([a-zA-Z0-9:\-_\.]+)`),
		Extract: func(matches []string) *ServiceCall {
			if len(matches) < 3 {
				return nil
			}
			return &ServiceCall{
				Method:   strings.ToUpper(matches[1]),
				ToService: "redis",
				Endpoint: matches[2],
				Protocol: "redis",
			}
		},
	})
}

// TraceDependencies analyzes logs to build a dependency map
func (t *Tracer) TraceDependencies(logs []*models.LogEntry, opts TraceOptions) (*DependencyMap, error) {
	if t.verbose {
		fmt.Printf("Tracing dependencies from %d logs...\n", len(logs))
	}

	// Process each log entry
	for _, log := range logs {
		// Extract service calls from log message
		calls := t.extractServiceCalls(log)

		for _, call := range calls {
			// Set the source service
			call.FromService = log.Service
			call.Timestamp = log.Timestamp
			call.Status = log.Status

			// Add to dependency map
			t.addServiceCall(call)
		}
	}

	// Build edges from accumulated data
	t.buildEdges()

	return t.depMap, nil
}

// extractServiceCalls finds service calls in a log message
func (t *Tracer) extractServiceCalls(log *models.LogEntry) []*ServiceCall {
	calls := make([]*ServiceCall, 0)
	message := log.Message

	// Try each pattern
	for _, pattern := range t.patterns {
		matches := pattern.Regex.FindStringSubmatch(message)
		if len(matches) > 0 {
			call := pattern.Extract(matches)
			if call != nil {
				calls = append(calls, call)
			}
		}
	}

	// Also check attributes for service call info
	if log.Attributes != nil {
		if targetService, ok := log.Attributes["target_service"].(string); ok {
			call := &ServiceCall{
				ToService: targetService,
				Protocol:  "unknown",
			}

			if method, ok := log.Attributes["http.method"].(string); ok {
				call.Method = method
				call.Protocol = "http"
			}

			if path, ok := log.Attributes["http.path"].(string); ok {
				call.Endpoint = path
			}

			if duration, ok := log.Attributes["duration"].(float64); ok {
				call.Duration = int64(duration)
			}

			calls = append(calls, call)
		}
	}

	return calls
}

// addServiceCall adds a service call to the dependency map
func (t *Tracer) addServiceCall(call *ServiceCall) {
	// Ensure source service node exists
	if _, exists := t.depMap.Services[call.FromService]; !exists {
		t.depMap.Services[call.FromService] = &ServiceNode{
			Name:      call.FromService,
			Type:      "service",
			Endpoints: make([]string, 0),
			Calls:     make([]*ServiceCall, 0),
			Metadata:  make(map[string]string),
			FirstSeen: call.Timestamp,
			LastSeen:  call.Timestamp,
		}
	}

	// Ensure target service node exists
	if _, exists := t.depMap.Services[call.ToService]; !exists {
		nodeType := "service"
		if call.ToService == "database" || call.ToService == "redis" || call.ToService == "kafka" {
			nodeType = call.ToService
		}

		t.depMap.Services[call.ToService] = &ServiceNode{
			Name:      call.ToService,
			Type:      nodeType,
			Endpoints: make([]string, 0),
			Calls:     make([]*ServiceCall, 0),
			Metadata:  make(map[string]string),
			FirstSeen: call.Timestamp,
			LastSeen:  call.Timestamp,
		}
	}

	// Add call to source service
	node := t.depMap.Services[call.FromService]
	node.Calls = append(node.Calls, call)
	node.LastSeen = call.Timestamp

	// Add endpoint to target service if not already present
	targetNode := t.depMap.Services[call.ToService]
	if call.Endpoint != "" && !contains(targetNode.Endpoints, call.Endpoint) {
		targetNode.Endpoints = append(targetNode.Endpoints, call.Endpoint)
	}
	targetNode.LastSeen = call.Timestamp
}

// buildEdges creates edges from accumulated service calls
func (t *Tracer) buildEdges() {
	edgeMap := make(map[string]*ServiceEdge)

	for serviceName, node := range t.depMap.Services {
		for _, call := range node.Calls {
			key := fmt.Sprintf("%s->%s:%s", serviceName, call.ToService, call.Protocol)

			if edge, exists := edgeMap[key]; exists {
				edge.CallCount++
				if call.Status == "error" {
					edge.ErrorCount++
				}
				if call.Duration > 0 {
					// Update average latency
					totalLatency := edge.AvgLatency * float64(edge.CallCount-1)
					edge.AvgLatency = (totalLatency + float64(call.Duration)) / float64(edge.CallCount)
				}
			} else {
				edgeMap[key] = &ServiceEdge{
					From:       serviceName,
					To:         call.ToService,
					CallCount:  1,
					ErrorCount: 0,
					AvgLatency: float64(call.Duration),
					Protocol:   call.Protocol,
				}
				if call.Status == "error" {
					edgeMap[key].ErrorCount = 1
				}
			}
		}
	}

	// Convert map to slice
	t.depMap.Edges = make([]*ServiceEdge, 0, len(edgeMap))
	for _, edge := range edgeMap {
		t.depMap.Edges = append(t.depMap.Edges, edge)
	}
}

// GetDependencies returns the dependency map for a specific service
func (t *Tracer) GetDependencies(serviceName string, maxDepth int) (*DependencyMap, error) {
	if maxDepth <= 0 {
		maxDepth = 3
	}

	result := &DependencyMap{
		Services: make(map[string]*ServiceNode),
		Edges:    make([]*ServiceEdge, 0),
		Analyzed: time.Now(),
	}

	// Check if service exists
	if _, exists := t.depMap.Services[serviceName]; !exists {
		return nil, fmt.Errorf("service %s not found in dependency map", serviceName)
	}

	// Traverse dependencies
	visited := make(map[string]bool)
	t.traverseDependencies(serviceName, 0, maxDepth, visited, result)

	// Add relevant edges
	for _, edge := range t.depMap.Edges {
		if _, hasFrom := result.Services[edge.From]; hasFrom {
			if _, hasTo := result.Services[edge.To]; hasTo {
				result.Edges = append(result.Edges, edge)
			}
		}
	}

	return result, nil
}

// traverseDependencies recursively traverses service dependencies
func (t *Tracer) traverseDependencies(serviceName string, depth, maxDepth int, visited map[string]bool, result *DependencyMap) {
	if depth >= maxDepth || visited[serviceName] {
		return
	}

	visited[serviceName] = true

	// Add service to result
	if node, exists := t.depMap.Services[serviceName]; exists {
		result.Services[serviceName] = node

		// Traverse dependencies
		for _, call := range node.Calls {
			if !visited[call.ToService] {
				t.traverseDependencies(call.ToService, depth+1, maxDepth, visited, result)
			}
		}
	}
}

// Helper function
func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

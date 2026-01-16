package datadog

import (
	"context"
	"fmt"
	"time"
)

// ServiceMapClient builds service dependency maps from APM data
type ServiceMapClient struct {
	apmClient *APMClient
}

// ServiceDependency represents a dependency between two services
type ServiceDependency struct {
	FromService  string
	ToService    string
	CallCount    int
	ErrorCount   int
	AvgLatency   time.Duration
	Protocol     string
	LastSeen     time.Time
}

// DependencyGraph represents the full service dependency graph
type DependencyGraph struct {
	Services     map[string]*ServiceNode
	Dependencies []*ServiceDependency
}

// ServiceNode represents a service in the dependency graph
type ServiceNode struct {
	Name         string
	Incoming     []*ServiceDependency
	Outgoing     []*ServiceDependency
	CallCount    int
	ErrorCount   int
	ErrorRate    float64
}

// GetServiceDependencies retrieves dependencies for a specific service
func (s *ServiceMapClient) GetServiceDependencies(ctx context.Context, service string, from, to time.Time) ([]*ServiceDependency, error) {
	// Search for traces involving this service
	req := &TraceSearchRequest{
		Query:    fmt.Sprintf("service:%s", service),
		Services: []string{service},
		From:     from,
		To:       to,
		Limit:    100,
	}

	traces, err := s.apmClient.SearchTraces(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to search traces: %w", err)
	}

	// Map to track dependencies
	depMap := make(map[string]*ServiceDependency)

	// Analyze traces to find dependencies
	for _, trace := range traces.Traces {
		// For each trace, we need to get full span details
		fullTrace, err := s.apmClient.GetTrace(ctx, trace.TraceID)
		if err != nil {
			continue // Skip traces we can't fully retrieve
		}

		// Build service call chain from spans
		s.analyzeTraceForDependencies(fullTrace, service, depMap)
	}

	// Convert map to slice
	deps := make([]*ServiceDependency, 0, len(depMap))
	for _, dep := range depMap {
		deps = append(deps, dep)
	}

	return deps, nil
}

// analyzeTraceForDependencies extracts service dependencies from a trace
func (s *ServiceMapClient) analyzeTraceForDependencies(trace *Trace, targetService string, depMap map[string]*ServiceDependency) {
	if len(trace.Spans) == 0 {
		return
	}

	// Build parent-child relationships
	spansByID := make(map[string]*Span)
	for _, span := range trace.Spans {
		spansByID[span.SpanID] = span
	}

	// Analyze span relationships to find service calls
	for _, span := range trace.Spans {
		if span.ParentID == "" {
			continue // Root span
		}

		parent, exists := spansByID[span.ParentID]
		if !exists {
			continue
		}

		// If parent and child are different services, that's a dependency
		if parent.Service != span.Service {
			fromService := parent.Service
			toService := span.Service

			// Only track if one of them is our target service
			if fromService != targetService && toService != targetService {
				continue
			}

			// Create dependency key
			key := fmt.Sprintf("%s->%s", fromService, toService)

			// Get or create dependency
			dep, exists := depMap[key]
			if !exists {
				dep = &ServiceDependency{
					FromService: fromService,
					ToService:   toService,
					LastSeen:    span.StartTime,
				}
				depMap[key] = dep
			}

			// Update stats
			dep.CallCount++
			if span.Error {
				dep.ErrorCount++
			}

			// Update average latency (running average)
			if dep.AvgLatency == 0 {
				dep.AvgLatency = span.Duration
			} else {
				// Simple moving average
				dep.AvgLatency = (dep.AvgLatency + span.Duration) / 2
			}

			// Update last seen
			if span.StartTime.After(dep.LastSeen) {
				dep.LastSeen = span.StartTime
			}

			// Determine protocol from tags or operation
			if dep.Protocol == "" {
				dep.Protocol = s.inferProtocol(span)
			}
		}
	}
}

// inferProtocol attempts to determine the protocol from span metadata
func (s *ServiceMapClient) inferProtocol(span *Span) string {
	// Check tags for protocol hints
	if protocol, ok := span.Tags["span.kind"]; ok {
		return protocol
	}

	// Infer from operation name
	switch {
	case contains(span.Operation, "http"), contains(span.Operation, "web"):
		return "http"
	case contains(span.Operation, "grpc"):
		return "grpc"
	case contains(span.Operation, "sql"), contains(span.Operation, "database"):
		return "sql"
	case contains(span.Operation, "redis"), contains(span.Operation, "cache"):
		return "redis"
	case contains(span.Operation, "kafka"), contains(span.Operation, "queue"):
		return "messaging"
	default:
		return "unknown"
	}
}

// BuildDependencyMap builds a complete dependency graph for all services
func (s *ServiceMapClient) BuildDependencyGraph(ctx context.Context, from, to time.Time) (*DependencyGraph, error) {
	// Search for all traces in the time window
	req := &TraceSearchRequest{
		Query: "*",
		From:  from,
		To:    to,
		Limit: 500,
	}

	traces, err := s.apmClient.SearchTraces(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to search traces: %w", err)
	}

	// Map to track all dependencies
	depMap := make(map[string]*ServiceDependency)
	serviceSet := make(map[string]bool)

	// Analyze each trace
	for _, trace := range traces.Traces {
		fullTrace, err := s.apmClient.GetTrace(ctx, trace.TraceID)
		if err != nil {
			continue
		}

		// Analyze for dependencies (pass empty string to collect all)
		s.analyzeTraceForDependencies(fullTrace, "", depMap)

		// Track all services
		serviceSet[trace.Service] = true
		for _, span := range fullTrace.Spans {
			serviceSet[span.Service] = true
		}
	}

	// Convert to slice
	deps := make([]*ServiceDependency, 0, len(depMap))
	for _, dep := range depMap {
		deps = append(deps, dep)
	}

	// Build service nodes
	nodes := make(map[string]*ServiceNode)
	for serviceName := range serviceSet {
		nodes[serviceName] = &ServiceNode{
			Name:     serviceName,
			Incoming: make([]*ServiceDependency, 0),
			Outgoing: make([]*ServiceDependency, 0),
		}
	}

	// Link dependencies to nodes
	for _, dep := range deps {
		if fromNode, ok := nodes[dep.FromService]; ok {
			fromNode.Outgoing = append(fromNode.Outgoing, dep)
			fromNode.CallCount += dep.CallCount
			fromNode.ErrorCount += dep.ErrorCount
		}
		if toNode, ok := nodes[dep.ToService]; ok {
			toNode.Incoming = append(toNode.Incoming, dep)
		}
	}

	// Calculate error rates
	for _, node := range nodes {
		if node.CallCount > 0 {
			node.ErrorRate = float64(node.ErrorCount) / float64(node.CallCount)
		}
	}

	return &DependencyGraph{
		Services:     nodes,
		Dependencies: deps,
	}, nil
}

// GetUpstreamServices returns services that call the given service
func (g *DependencyGraph) GetUpstreamServices(service string) []string {
	node, exists := g.Services[service]
	if !exists {
		return []string{}
	}

	upstream := make([]string, 0, len(node.Incoming))
	for _, dep := range node.Incoming {
		upstream = append(upstream, dep.FromService)
	}
	return upstream
}

// GetDownstreamServices returns services called by the given service
func (g *DependencyGraph) GetDownstreamServices(service string) []string {
	node, exists := g.Services[service]
	if !exists {
		return []string{}
	}

	downstream := make([]string, 0, len(node.Outgoing))
	for _, dep := range node.Outgoing {
		downstream = append(downstream, dep.ToService)
	}
	return downstream
}

// GetCriticalPath finds the path with highest error rate to a service
func (g *DependencyGraph) GetCriticalPath(service string) []*ServiceDependency {
	node, exists := g.Services[service]
	if !exists {
		return []*ServiceDependency{}
	}

	// Find incoming dependency with highest error rate
	var maxErrorDep *ServiceDependency
	maxErrorRate := 0.0

	for _, dep := range node.Incoming {
		errorRate := 0.0
		if dep.CallCount > 0 {
			errorRate = float64(dep.ErrorCount) / float64(dep.CallCount)
		}
		if errorRate > maxErrorRate {
			maxErrorRate = errorRate
			maxErrorDep = dep
		}
	}

	if maxErrorDep == nil {
		return []*ServiceDependency{}
	}

	// Recursively build path
	path := []*ServiceDependency{maxErrorDep}
	upstreamPath := g.GetCriticalPath(maxErrorDep.FromService)
	if len(upstreamPath) > 0 {
		path = append(upstreamPath, path...)
	}

	return path
}

// Helper function
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr ||
		(len(s) > len(substr) &&
			(s[:len(substr)] == substr || s[len(s)-len(substr):] == substr)))
}

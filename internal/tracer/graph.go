package tracer

import (
	"encoding/json"
	"fmt"
	"strings"
)

// GraphBuilder builds visualization graphs from dependency maps
type GraphBuilder struct {
	depMap *DependencyMap
}

// NewGraphBuilder creates a new graph builder
func NewGraphBuilder(depMap *DependencyMap) *GraphBuilder {
	return &GraphBuilder{
		depMap: depMap,
	}
}

// BuildGraph creates a dependency graph for visualization
func (gb *GraphBuilder) BuildGraph() *DependencyGraph {
	graph := &DependencyGraph{
		Nodes: make([]*GraphNode, 0),
		Edges: make([]*GraphEdge, 0),
	}

	// Create nodes
	for name, service := range gb.depMap.Services {
		node := &GraphNode{
			ID:       name,
			Label:    name,
			Type:     service.Type,
			Metadata: service.Metadata,
		}

		// Add endpoint count to metadata
		if node.Metadata == nil {
			node.Metadata = make(map[string]string)
		}
		node.Metadata["endpoint_count"] = fmt.Sprintf("%d", len(service.Endpoints))
		node.Metadata["call_count"] = fmt.Sprintf("%d", len(service.Calls))

		graph.Nodes = append(graph.Nodes, node)
	}

	// Create edges
	for _, edge := range gb.depMap.Edges {
		graphEdge := &GraphEdge{
			From:   edge.From,
			To:     edge.To,
			Weight: edge.CallCount,
		}

		// Build label with stats
		label := fmt.Sprintf("%s (%d calls", edge.Protocol, edge.CallCount)
		if edge.ErrorCount > 0 {
			label += fmt.Sprintf(", %d errors", edge.ErrorCount)
		}
		if edge.AvgLatency > 0 {
			label += fmt.Sprintf(", %.0fms", edge.AvgLatency)
		}
		label += ")"
		graphEdge.Label = label

		graph.Edges = append(graph.Edges, graphEdge)
	}

	return graph
}

// ToJSON converts the dependency graph to JSON
func (gb *GraphBuilder) ToJSON() (string, error) {
	graph := gb.BuildGraph()

	data, err := json.MarshalIndent(graph, "", "  ")
	if err != nil {
		return "", fmt.Errorf("failed to marshal graph: %w", err)
	}

	return string(data), nil
}

// ToDOT converts the dependency graph to DOT format for Graphviz
func (gb *GraphBuilder) ToDOT() string {
	var builder strings.Builder

	builder.WriteString("digraph dependencies {\n")
	builder.WriteString("  rankdir=LR;\n")
	builder.WriteString("  node [shape=box, style=rounded];\n\n")

	// Define node styles by type
	nodeColors := map[string]string{
		"service":  "lightblue",
		"database": "lightgreen",
		"redis":    "orange",
		"kafka":    "yellow",
		"api":      "lightblue",
		"worker":   "lightgray",
	}

	// Write nodes with styling
	for name, service := range gb.depMap.Services {
		color := nodeColors[service.Type]
		if color == "" {
			color = "white"
		}

		label := name
		if len(service.Endpoints) > 0 {
			label += fmt.Sprintf("\\n(%d endpoints)", len(service.Endpoints))
		}

		builder.WriteString(fmt.Sprintf("  \"%s\" [label=\"%s\", fillcolor=%s, style=\"rounded,filled\"];\n",
			name, label, color))
	}

	builder.WriteString("\n")

	// Write edges
	for _, edge := range gb.depMap.Edges {
		// Determine edge color based on error rate
		edgeColor := "black"
		if edge.CallCount > 0 {
			errorRate := float64(edge.ErrorCount) / float64(edge.CallCount)
			if errorRate > 0.1 {
				edgeColor = "red"
			} else if errorRate > 0.05 {
				edgeColor = "orange"
			}
		}

		// Edge label with stats
		label := fmt.Sprintf("%s\\n%d calls", edge.Protocol, edge.CallCount)
		if edge.ErrorCount > 0 {
			label += fmt.Sprintf("\\n%d errors", edge.ErrorCount)
		}
		if edge.AvgLatency > 0 {
			label += fmt.Sprintf("\\n%.0fms", edge.AvgLatency)
		}

		// Edge thickness based on call count
		penwidth := 1.0
		if edge.CallCount > 100 {
			penwidth = 3.0
		} else if edge.CallCount > 10 {
			penwidth = 2.0
		}

		builder.WriteString(fmt.Sprintf("  \"%s\" -> \"%s\" [label=\"%s\", color=%s, penwidth=%.1f];\n",
			edge.From, edge.To, label, edgeColor, penwidth))
	}

	builder.WriteString("}\n")

	return builder.String()
}

// ToMermaid converts the dependency graph to Mermaid format
func (gb *GraphBuilder) ToMermaid() string {
	var builder strings.Builder

	builder.WriteString("graph LR\n")

	// Define node styles
	nodeStyles := make(map[string]string)
	styleIndex := 0

	for name, service := range gb.depMap.Services {
		// Create sanitized node ID
		nodeID := sanitizeID(name)

		// Node label
		label := name
		if len(service.Endpoints) > 0 {
			label += fmt.Sprintf("<br/>%d endpoints", len(service.Endpoints))
		}

		// Define node style based on type
		style := "default"
		switch service.Type {
		case "database":
			style = "fill:#90EE90"
		case "redis":
			style = "fill:#FFA500"
		case "kafka":
			style = "fill:#FFFF00"
		case "service", "api":
			style = "fill:#ADD8E6"
		}

		if _, exists := nodeStyles[style]; !exists {
			nodeStyles[style] = fmt.Sprintf("style%d", styleIndex)
			styleIndex++
		}

		builder.WriteString(fmt.Sprintf("  %s[\"%s\"]\n", nodeID, label))
		builder.WriteString(fmt.Sprintf("  class %s %s\n", nodeID, nodeStyles[style]))
	}

	builder.WriteString("\n")

	// Write edges
	for _, edge := range gb.depMap.Edges {
		fromID := sanitizeID(edge.From)
		toID := sanitizeID(edge.To)

		// Edge label
		label := fmt.Sprintf("%s: %d calls", edge.Protocol, edge.CallCount)
		if edge.ErrorCount > 0 {
			label += fmt.Sprintf(", %d errors", edge.ErrorCount)
		}

		builder.WriteString(fmt.Sprintf("  %s -->|%s| %s\n", fromID, label, toID))
	}

	// Write style definitions
	builder.WriteString("\n")
	for style, className := range nodeStyles {
		builder.WriteString(fmt.Sprintf("  classDef %s %s\n", className, style))
	}

	return builder.String()
}

// ToText converts the dependency map to human-readable text
func (gb *GraphBuilder) ToText() string {
	var builder strings.Builder

	builder.WriteString("Service Dependency Map\n")
	builder.WriteString(strings.Repeat("=", 80) + "\n\n")

	// List services
	builder.WriteString("Services:\n")
	for name, service := range gb.depMap.Services {
		builder.WriteString(fmt.Sprintf("  • %s [%s]\n", name, service.Type))
		if len(service.Endpoints) > 0 {
			builder.WriteString(fmt.Sprintf("    Endpoints: %d\n", len(service.Endpoints)))
		}
		if len(service.Calls) > 0 {
			builder.WriteString(fmt.Sprintf("    Outbound calls: %d\n", len(service.Calls)))
		}
	}

	builder.WriteString("\n")

	// List dependencies
	builder.WriteString("Dependencies:\n")
	for _, edge := range gb.depMap.Edges {
		builder.WriteString(fmt.Sprintf("  %s → %s\n", edge.From, edge.To))
		builder.WriteString(fmt.Sprintf("    Protocol: %s\n", edge.Protocol))
		builder.WriteString(fmt.Sprintf("    Calls: %d", edge.CallCount))
		if edge.ErrorCount > 0 {
			errorRate := float64(edge.ErrorCount) / float64(edge.CallCount) * 100
			builder.WriteString(fmt.Sprintf(" (%.1f%% errors)", errorRate))
		}
		builder.WriteString("\n")
		if edge.AvgLatency > 0 {
			builder.WriteString(fmt.Sprintf("    Avg latency: %.0fms\n", edge.AvgLatency))
		}
		builder.WriteString("\n")
	}

	return builder.String()
}

// GetServiceStats returns statistics for a specific service
func (gb *GraphBuilder) GetServiceStats(serviceName string) (map[string]interface{}, error) {
	service, exists := gb.depMap.Services[serviceName]
	if !exists {
		return nil, fmt.Errorf("service %s not found", serviceName)
	}

	// Count incoming edges
	incomingCount := 0
	incomingServices := make([]string, 0)
	for _, edge := range gb.depMap.Edges {
		if edge.To == serviceName {
			incomingCount += edge.CallCount
			incomingServices = append(incomingServices, edge.From)
		}
	}

	// Count outgoing edges
	outgoingCount := 0
	outgoingServices := make([]string, 0)
	for _, edge := range gb.depMap.Edges {
		if edge.From == serviceName {
			outgoingCount += edge.CallCount
			outgoingServices = append(outgoingServices, edge.To)
		}
	}

	stats := map[string]interface{}{
		"name":               serviceName,
		"type":               service.Type,
		"endpoint_count":     len(service.Endpoints),
		"outbound_calls":     len(service.Calls),
		"incoming_count":     incomingCount,
		"incoming_services":  incomingServices,
		"outgoing_count":     outgoingCount,
		"outgoing_services":  outgoingServices,
		"dependencies_count": len(outgoingServices),
		"dependents_count":   len(incomingServices),
	}

	return stats, nil
}

// sanitizeID creates a valid Mermaid node ID
func sanitizeID(name string) string {
	// Replace special characters
	id := strings.ReplaceAll(name, "-", "_")
	id = strings.ReplaceAll(id, ".", "_")
	id = strings.ReplaceAll(id, ":", "_")
	return id
}

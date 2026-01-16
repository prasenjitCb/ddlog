package tracer

import "time"

// ServiceCall represents a call from one service to another
type ServiceCall struct {
	FromService string    `json:"from_service"`
	ToService   string    `json:"to_service"`
	Method      string    `json:"method"`      // HTTP method or RPC method
	Endpoint    string    `json:"endpoint"`    // URL path or RPC endpoint
	Protocol    string    `json:"protocol"`    // http, grpc, kafka, etc.
	Timestamp   time.Time `json:"timestamp"`
	Duration    int64     `json:"duration_ms"` // milliseconds
	Status      string    `json:"status"`      // success, error, timeout
	TraceID     string    `json:"trace_id,omitempty"`
}

// ServiceNode represents a service in the dependency graph
type ServiceNode struct {
	Name        string            `json:"name"`
	Type        string            `json:"type"`        // api, worker, database, cache, queue
	Endpoints   []string          `json:"endpoints"`   // list of endpoints this service exposes
	Calls       []*ServiceCall    `json:"calls"`       // outbound calls this service makes
	Metadata    map[string]string `json:"metadata"`
	FirstSeen   time.Time         `json:"first_seen"`
	LastSeen    time.Time         `json:"last_seen"`
}

// ServiceEdge represents a dependency between services
type ServiceEdge struct {
	From       string  `json:"from"`
	To         string  `json:"to"`
	CallCount  int     `json:"call_count"`
	ErrorCount int     `json:"error_count"`
	AvgLatency float64 `json:"avg_latency_ms"`
	Protocol   string  `json:"protocol"`
}

// DependencyMap contains the complete service dependency information
type DependencyMap struct {
	Services map[string]*ServiceNode `json:"services"` // key is service name
	Edges    []*ServiceEdge          `json:"edges"`
	Analyzed time.Time               `json:"analyzed"`
}

// DependencyGraph represents the graph structure for visualization
type DependencyGraph struct {
	Nodes []*GraphNode `json:"nodes"`
	Edges []*GraphEdge `json:"edges"`
}

// GraphNode represents a node in the visualization graph
type GraphNode struct {
	ID       string            `json:"id"`
	Label    string            `json:"label"`
	Type     string            `json:"type"`
	Metadata map[string]string `json:"metadata"`
}

// GraphEdge represents an edge in the visualization graph
type GraphEdge struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Label  string `json:"label,omitempty"`
	Weight int    `json:"weight"` // based on call count
}

// TraceOptions configures the dependency tracer
type TraceOptions struct {
	Service        string   // filter by specific service
	TimeRange      string   // time range for analysis
	MaxDepth       int      // max depth for dependency traversal
	IncludeErrors  bool     // include error calls
	Protocols      []string // filter by protocols (http, grpc, etc.)
}

// CodeReference represents a service call found in code
type CodeReference struct {
	File       string `json:"file"`
	Line       int    `json:"line"`
	Service    string `json:"service"`
	Endpoint   string `json:"endpoint"`
	Method     string `json:"method"`
	Protocol   string `json:"protocol"`
	Confidence float64 `json:"confidence"`
}

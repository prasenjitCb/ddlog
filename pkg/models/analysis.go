package models

import "time"

// AnalysisResult represents the result of AI-powered log analysis
type AnalysisResult struct {
	Summary         string            `json:"summary"`
	RootCause       *RootCause        `json:"root_cause,omitempty"`
	Recommendations []*Recommendation `json:"recommendations"`
	CodeReferences  []*CodeReference  `json:"code_references,omitempty"`
	ServiceImpact   *ServiceImpact    `json:"service_impact,omitempty"`
	Severity        string            `json:"severity"` // critical, high, medium, low
	AnalyzedAt      time.Time         `json:"analyzed_at"`
	Model           string            `json:"model"`
}

// RootCause represents the identified root cause of an issue
type RootCause struct {
	Description      string      `json:"description"`
	Confidence       float64     `json:"confidence"` // 0.0 to 1.0
	Evidence         []*Evidence `json:"evidence"`
	AffectedServices []string    `json:"affected_services,omitempty"`
	Category         string      `json:"category"` // bug, performance, configuration, dependency, etc.
}

// Evidence represents supporting evidence for a root cause
type Evidence struct {
	Type        string `json:"type"`        // log, stack_trace, code, metric
	Description string `json:"description"`
	Source      string `json:"source,omitempty"`
	LineNumber  int    `json:"line_number,omitempty"`
}

// Recommendation represents a suggested fix or action
type Recommendation struct {
	Title       string             `json:"title"`
	Description string             `json:"description"`
	Priority    string             `json:"priority"` // high, medium, low
	CodeChanges []*SuggestedChange `json:"code_changes,omitempty"`
	Steps       []string           `json:"steps,omitempty"`
	References  []string           `json:"references,omitempty"` // URLs to docs, issues, etc.
}

// SuggestedChange represents a suggested code change
type SuggestedChange struct {
	File        string `json:"file"`
	Line        int    `json:"line,omitempty"`
	Description string `json:"description"`
	Before      string `json:"before,omitempty"`
	After       string `json:"after,omitempty"`
	Reason      string `json:"reason"`
}

// CodeReference represents a reference to relevant code
type CodeReference struct {
	File       string  `json:"file"`
	Line       int     `json:"line"`
	Function   string  `json:"function,omitempty"`
	Context    string  `json:"context"`
	Relevance  float64 `json:"relevance"` // 0.0 to 1.0
	Annotation string  `json:"annotation,omitempty"`
}

// ServiceImpact represents the impact on services
type ServiceImpact struct {
	AffectedServices []string          `json:"affected_services"`
	ImpactLevel      string            `json:"impact_level"` // critical, high, medium, low
	Description      string            `json:"description"`
	UserImpact       string            `json:"user_impact,omitempty"`
	Metrics          map[string]string `json:"metrics,omitempty"`
}

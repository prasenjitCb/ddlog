package correlator

import (
	"github.com/yourusername/ddlog/internal/analyzer"
	"github.com/yourusername/ddlog/pkg/models"
)

// CorrelationResult represents the result of correlating a log with code
type CorrelationResult struct {
	LogEntry       *models.LogEntry       `json:"log_entry"`
	StackTrace     *analyzer.StackTrace   `json:"stack_trace,omitempty"`
	CodeMatches    []*CodeMatch           `json:"code_matches"`
	ErrorMatches   []*analyzer.Match      `json:"error_matches,omitempty"`
	Confidence     float64                `json:"confidence"` // 0.0 to 1.0
	Summary        string                 `json:"summary"`
}

// CodeMatch represents a matched code location from a stack frame
type CodeMatch struct {
	Frame          *analyzer.Frame `json:"frame"`
	FilePath       string          `json:"file_path"`       // Actual file path found
	Line           int             `json:"line"`
	Function       string          `json:"function"`
	Code           string          `json:"code"`            // The actual code at that line
	Context        []string        `json:"context"`         // Surrounding lines
	MatchType      string          `json:"match_type"`      // exact, fuzzy, none
	Confidence     float64         `json:"confidence"`      // 0.0 to 1.0
}

// CorrelationOptions contains options for correlation
type CorrelationOptions struct {
	BasePath       string
	MaxMatches     int
	IncludeContext bool
	ContextLines   int
}

// FileLocation represents a location in a file
type FileLocation struct {
	Path    string
	Line    int
	Column  int
	Exists  bool
}

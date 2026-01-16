package correlator

import (
	"fmt"
	"strings"

	"github.com/yourusername/ddlog/internal/analyzer"
	"github.com/yourusername/ddlog/pkg/models"
)

// Correlator correlates logs with code
type Correlator struct {
	basePath   string
	parser     *analyzer.StackTraceParser
	searcher   *analyzer.CodeSearcher
	matcher    *Matcher
	scorer     *Scorer
}

// NewCorrelator creates a new correlator
func NewCorrelator(basePath string) *Correlator {
	return &Correlator{
		basePath:   basePath,
		parser:     analyzer.NewStackTraceParser(),
		searcher:   analyzer.NewCodeSearcher(basePath),
		matcher:    NewMatcher(basePath),
		scorer:     NewScorer(),
	}
}

// CorrelateLog correlates a log entry with code
func (c *Correlator) CorrelateLog(log *models.LogEntry, opts CorrelationOptions) (*CorrelationResult, error) {
	result := &CorrelationResult{
		LogEntry:    log,
		CodeMatches: make([]*CodeMatch, 0),
	}

	// Parse stack trace if present
	if log.HasStackTrace() {
		stackTrace, err := c.parser.Parse(log.StackTrace)
		if err == nil {
			result.StackTrace = stackTrace
			matches, err := c.correlateStackTrace(stackTrace, opts)
			if err == nil {
				result.CodeMatches = append(result.CodeMatches, matches...)
			}
		}
	}

	// Search for error message in code
	if log.Message != "" {
		errorMatches, err := c.searcher.SearchError(log.Message)
		if err == nil && len(errorMatches) > 0 {
			result.ErrorMatches = errorMatches
		}
	}

	// Calculate confidence score
	result.Confidence = c.scorer.ScoreCorrelationResult(result)

	// Generate summary
	result.Summary = c.generateSummary(result)

	return result, nil
}

// CorrelateStackTrace correlates a parsed stack trace with code
func (c *Correlator) CorrelateStackTrace(trace *analyzer.StackTrace) (*CorrelationResult, error) {
	opts := CorrelationOptions{
		BasePath:       c.basePath,
		MaxMatches:     10,
		IncludeContext: true,
		ContextLines:   3,
	}

	matches, err := c.correlateStackTrace(trace, opts)
	if err != nil {
		return nil, err
	}

	result := &CorrelationResult{
		StackTrace:  trace,
		CodeMatches: matches,
	}

	result.Confidence = c.scorer.ScoreCorrelationResult(result)
	result.Summary = c.generateSummary(result)

	return result, nil
}

// correlateStackTrace internal method to correlate stack trace frames
func (c *Correlator) correlateStackTrace(trace *analyzer.StackTrace, opts CorrelationOptions) ([]*CodeMatch, error) {
	var matches []*CodeMatch

	for _, frame := range trace.Frames {
		match := c.correlateFrame(frame, opts)
		if match != nil {
			matches = append(matches, match)
		}

		if opts.MaxMatches > 0 && len(matches) >= opts.MaxMatches {
			break
		}
	}

	// Rank matches by confidence
	matches = c.scorer.RankCodeMatches(matches)

	return matches, nil
}

// correlateFrame correlates a single stack frame with code
func (c *Correlator) correlateFrame(frame *analyzer.Frame, opts CorrelationOptions) *CodeMatch {
	match := &CodeMatch{
		Frame:    frame,
		Function: frame.Function,
		Line:     frame.Line,
	}

	// Try to find the file
	location, err := c.matcher.MatchStackFrame(frame)
	if err != nil || !location.Exists {
		match.MatchType = "none"
		match.Confidence = 0.0
		return match
	}

	match.FilePath = location.Path
	match.MatchType = "exact" // We found the file

	// Read the code at the line
	if opts.IncludeContext {
		code, context, err := c.matcher.ReadCodeAtLine(location.Path, location.Line, opts.ContextLines)
		if err == nil {
			match.Code = code
			match.Context = context
		}
	} else {
		code, _, err := c.matcher.ReadCodeAtLine(location.Path, location.Line, 0)
		if err == nil {
			match.Code = code
		}
	}

	// Calculate confidence
	match.Confidence = c.scorer.ScoreCodeMatch(match)

	return match
}

// generateSummary generates a human-readable summary
func (c *Correlator) generateSummary(result *CorrelationResult) string {
	var parts []string

	if result.StackTrace != nil {
		parts = append(parts, fmt.Sprintf("Parsed %s stack trace with %d frames",
			result.StackTrace.Language, len(result.StackTrace.Frames)))
	}

	matchedCount := 0
	for _, match := range result.CodeMatches {
		if match.MatchType != "none" && match.FilePath != "" {
			matchedCount++
		}
	}

	if matchedCount > 0 {
		parts = append(parts, fmt.Sprintf("Found %d code locations", matchedCount))
	}

	if len(result.ErrorMatches) > 0 {
		parts = append(parts, fmt.Sprintf("Found %d error message matches in code", len(result.ErrorMatches)))
	}

	if result.Confidence > 0.8 {
		parts = append(parts, "High confidence correlation")
	} else if result.Confidence > 0.5 {
		parts = append(parts, "Medium confidence correlation")
	} else if result.Confidence > 0 {
		parts = append(parts, "Low confidence correlation")
	} else {
		parts = append(parts, "No correlation found")
	}

	if len(parts) == 0 {
		return "No correlation analysis available"
	}

	return strings.Join(parts, ". ")
}

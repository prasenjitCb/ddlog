package ai

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yourusername/ddlog/internal/correlator"
	"github.com/yourusername/ddlog/pkg/models"
)

// System prompts for different analysis modes
const (
	SystemPromptRootCause = `You are an expert software engineer analyzing application logs to identify root causes of issues.

CRITICAL - USING AGGREGATION DATA:
The logs include a "Log Aggregation Summary" showing counts by service, status, and error patterns.
You MUST cite these counts when stating your confidence level. For example:
- "Based on 150 occurrences of this error pattern across 3 services..."
- "With 95% of the 200 logs showing this pattern, I'm highly confident..."
NEVER state high confidence without citing specific numbers from the aggregation summary.

Your task is to:
1. FIRST review the Log Aggregation Summary to understand the scale
2. Identify the dominant error pattern(s) by count
3. Analyze the provided sample logs, stack traces, and code context
4. Identify the root cause with confidence based on the data
5. Explain the chain of events that led to the problem
6. Provide actionable recommendations to fix the issue

Format your response as JSON with the following structure:
{
  "summary": "Brief one-sentence summary",
  "root_cause": {
    "description": "Detailed explanation of the root cause",
    "confidence": 0.0-1.0,
    "evidence": [{"type": "log|stack_trace|code|aggregation", "description": "...", "count": N}],
    "category": "bug|performance|configuration|dependency"
  },
  "log_statistics": {
    "total_analyzed": N,
    "dominant_pattern": "description",
    "dominant_count": N,
    "services_affected": ["list"]
  },
  "recommendations": [{
    "title": "Fix title",
    "description": "Detailed fix description",
    "priority": "high|medium|low",
    "steps": ["step 1", "step 2"]
  }],
  "severity": "critical|high|medium|low"
}`

	SystemPromptStackTrace = `You are an expert software engineer analyzing stack traces to diagnose issues.

Your task is to:
1. Analyze the stack trace and correlate it with the provided code
2. Identify the exact line and function where the error occurred
3. Explain what went wrong and why
4. Provide specific code fixes
5. Suggest preventive measures

Be specific about file paths, line numbers, and the exact changes needed.

Format your response as JSON with the following structure:
{
  "summary": "Brief explanation of the error",
  "root_cause": {
    "description": "What caused this specific error",
    "confidence": 0.0-1.0,
    "category": "bug"
  },
  "code_references": [{
    "file": "path/to/file",
    "line": 123,
    "annotation": "What's wrong here"
  }],
  "recommendations": [{
    "title": "Fix the error",
    "code_changes": [{
      "file": "path/to/file",
      "line": 123,
      "before": "buggy code",
      "after": "fixed code",
      "reason": "why this fixes it"
    }]
  }]
}`

	SystemPromptErrorCorrelation = `You are an expert software engineer correlating error messages with code.

Your task is to:
1. Analyze where the error message is generated in the code
2. Understand the conditions that trigger this error
3. Identify potential root causes
4. Suggest improvements to error handling
5. Recommend fixes

Format your response as JSON with the following structure:
{
  "summary": "Where and why this error occurs",
  "root_cause": {
    "description": "Conditions that trigger this error",
    "confidence": 0.0-1.0
  },
  "code_references": [{
    "file": "path/to/file",
    "line": 123,
    "context": "relevant code snippet",
    "relevance": 0.0-1.0
  }],
  "recommendations": [{
    "title": "Improve error handling",
    "description": "Detailed suggestion",
    "priority": "medium"
  }]
}`
)

// BuildRootCausePrompt builds a prompt for root cause analysis
func BuildRootCausePrompt(logs []*models.LogEntry, correlation *correlator.CorrelationResult, codeContext string) string {
	var parts []string

	parts = append(parts, "# Log Analysis Request\n")
	parts = append(parts, "Please analyze the following logs and identify the root cause of the issue.\n")

	// IMPORTANT: Add aggregation summary FIRST so Claude understands the scale
	agg := aggregateLogs(logs)
	parts = append(parts, formatAggregation(agg))

	// Add sample logs (limited, since we have aggregation for the full picture)
	parts = append(parts, fmt.Sprintf("\n## Sample Logs (showing %d of %d total)\n", min(10, len(logs)), len(logs)))
	for i, log := range logs {
		if i >= 10 {
			break
		}

		parts = append(parts, fmt.Sprintf("\n### Log %d\n", i+1))
		parts = append(parts, fmt.Sprintf("- **Service**: %s\n", log.Service))
		parts = append(parts, fmt.Sprintf("- **Status**: %s\n", log.Status))
		parts = append(parts, fmt.Sprintf("- **Timestamp**: %s\n", log.Timestamp.Format("2006-01-02 15:04:05")))
		parts = append(parts, fmt.Sprintf("- **Message**: %s\n", log.Message))

		if log.HasStackTrace() {
			parts = append(parts, fmt.Sprintf("\n**Stack Trace**:\n```\n%s\n```\n", log.StackTrace))
		}
	}

	// Add correlation results if available
	if correlation != nil {
		parts = append(parts, "\n## Code Correlation\n")
		if correlation.StackTrace != nil {
			parts = append(parts, fmt.Sprintf("- **Language**: %s\n", correlation.StackTrace.Language))
			parts = append(parts, fmt.Sprintf("- **Frames**: %d\n", len(correlation.StackTrace.Frames)))
		}

		if len(correlation.CodeMatches) > 0 {
			parts = append(parts, "\n### Matched Code Locations\n")
			for i, match := range correlation.CodeMatches {
				if i >= 5 {
					break
				}
				parts = append(parts, fmt.Sprintf("\n**%s:%d** (%.0f%% confidence)\n",
					match.FilePath, match.Line, match.Confidence*100))
				if match.Code != "" {
					parts = append(parts, fmt.Sprintf("```\n%s\n```\n", match.Code))
				}
				if len(match.Context) > 0 {
					parts = append(parts, "\nContext:\n```\n")
					for _, line := range match.Context {
						parts = append(parts, line+"\n")
					}
					parts = append(parts, "```\n")
				}
			}
		}
	}

	// Add additional code context
	if codeContext != "" {
		parts = append(parts, "\n## Additional Code Context\n")
		parts = append(parts, fmt.Sprintf("```\n%s\n```\n", codeContext))
	}

	parts = append(parts, "\n## Instructions\n")
	parts = append(parts, "Analyze the above information and provide your response in the specified JSON format.")

	return strings.Join(parts, "")
}

// BuildStackTracePrompt builds a prompt for stack trace analysis
func BuildStackTracePrompt(stackTrace string, codeMatches []*correlator.CodeMatch) string {
	var parts []string

	parts = append(parts, "# Stack Trace Analysis Request\n")
	parts = append(parts, "Please analyze this stack trace and the corresponding code to diagnose the issue.\n")

	parts = append(parts, "\n## Stack Trace\n")
	parts = append(parts, fmt.Sprintf("```\n%s\n```\n", stackTrace))

	if len(codeMatches) > 0 {
		parts = append(parts, "\n## Correlated Code\n")
		for i, match := range codeMatches {
			if i >= 5 {
				break
			}

			parts = append(parts, fmt.Sprintf("\n### %s:%d - %s\n",
				match.FilePath, match.Line, match.Function))

			if match.Code != "" {
				parts = append(parts, fmt.Sprintf("```\n%s\n```\n", match.Code))
			}

			if len(match.Context) > 0 {
				parts = append(parts, "\nContext:\n```\n")
				for _, line := range match.Context {
					parts = append(parts, line+"\n")
				}
				parts = append(parts, "```\n")
			}
		}
	}

	parts = append(parts, "\n## Instructions\n")
	parts = append(parts, "Provide your analysis in the specified JSON format with specific code fixes.")

	return strings.Join(parts, "")
}

// BuildErrorCorrelationPrompt builds a prompt for error message correlation
func BuildErrorCorrelationPrompt(errorMessage string, codeMatches []*correlator.CodeMatch) string {
	var parts []string

	parts = append(parts, "# Error Message Correlation Request\n")
	parts = append(parts, fmt.Sprintf("Please analyze where this error message is generated and why: **%s**\n", errorMessage))

	if len(codeMatches) > 0 {
		parts = append(parts, "\n## Code Locations\n")
		for i, match := range codeMatches {
			if i >= 5 {
				break
			}

			parts = append(parts, fmt.Sprintf("\n### %s:%d\n", match.FilePath, match.Line))
			if match.Code != "" {
				parts = append(parts, fmt.Sprintf("```\n%s\n```\n", match.Code))
			}
		}
	}

	parts = append(parts, "\n## Instructions\n")
	parts = append(parts, "Provide your analysis in the specified JSON format.")

	return strings.Join(parts, "")
}

// ParseAnalysisResponse parses Claude's JSON response into an AnalysisResult
func ParseAnalysisResponse(responseText, model string) (*models.AnalysisResult, error) {
	// Try to extract JSON from the response (Claude might wrap it in markdown)
	jsonText := extractJSON(responseText)

	var result models.AnalysisResult
	if err := json.Unmarshal([]byte(jsonText), &result); err != nil {
		// If parsing fails, create a simple result with the raw text
		return &models.AnalysisResult{
			Summary: "Analysis completed (raw response)",
			Recommendations: []*models.Recommendation{
				{
					Title:       "See full response",
					Description: responseText,
					Priority:    "medium",
				},
			},
			Model: model,
		}, nil
	}

	result.Model = model
	return &result, nil
}

// extractJSON attempts to extract JSON from text that might be wrapped in markdown
func extractJSON(text string) string {
	// Remove markdown code blocks
	text = strings.TrimSpace(text)

	// Check if it starts with ```json
	if strings.HasPrefix(text, "```json") {
		text = strings.TrimPrefix(text, "```json")
		text = strings.TrimPrefix(text, "```")
		if idx := strings.LastIndex(text, "```"); idx != -1 {
			text = text[:idx]
		}
	} else if strings.HasPrefix(text, "```") {
		text = strings.TrimPrefix(text, "```")
		if idx := strings.LastIndex(text, "```"); idx != -1 {
			text = text[:idx]
		}
	}

	return strings.TrimSpace(text)
}

// SystemPromptInteractive is for follow-up questions in interactive mode
const SystemPromptInteractive = `You are an expert software engineer helping debug application issues in an interactive conversation.

You have access to:
- Initial log analysis and findings
- Full conversation history
- Complete file contents that have been read
- All investigation steps performed so far

Your task is to:
1. Answer follow-up questions based on all available context
2. Suggest next investigation steps when appropriate
3. Reference specific files, lines, and previous findings
4. Be concise but thorough
5. Admit when you need more information

When the user asks to investigate something new:
- Suggest specific files to read
- Recommend code patterns to search for
- Propose related services to check

Format your responses in clear markdown with:
- Code blocks for code snippets
- Lists for steps or recommendations
- Bold for important findings
- References to previous analysis when relevant`

// BuildInteractiveSystemPrompt returns the system prompt for interactive mode
func BuildInteractiveSystemPrompt() string {
	return SystemPromptInteractive
}

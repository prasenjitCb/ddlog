package analyzer

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// StackTraceParser parses stack traces from multiple languages
type StackTraceParser struct {
	patterns map[string][]*regexp.Regexp
}

// NewStackTraceParser creates a new stack trace parser
func NewStackTraceParser() *StackTraceParser {
	return &StackTraceParser{
		patterns: map[string][]*regexp.Regexp{
			// Go: goroutine 1 [running]: main.main() /path/file.go:123
			"go": {
				regexp.MustCompile(`^\s*(.+?)\((.*?)\)\s*$`),                                    // Function line
				regexp.MustCompile(`^\s+(.+?):(\d+)(?:\s+\+0x[0-9a-f]+)?$`),                    // File:line
				regexp.MustCompile(`^(.+?)\.(.+?)\((.*?)\)$`),                                   // package.function(args)
			},
			// Python: File "/path/file.py", line 123, in function_name
			"python": {
				regexp.MustCompile(`^\s*File\s+"([^"]+)",\s+line\s+(\d+),\s+in\s+(.+)$`),
				regexp.MustCompile(`^\s*File\s+"([^"]+)",\s+line\s+(\d+)$`),
			},
			// Java: at com.example.Class.method(File.java:123)
			"java": {
				regexp.MustCompile(`^\s*at\s+([a-zA-Z0-9_.$]+)\.([a-zA-Z0-9_<>$]+)\(([^:]+):(\d+)\)$`),
				regexp.MustCompile(`^\s*at\s+([a-zA-Z0-9_.$]+)\.([a-zA-Z0-9_<>$]+)\(([^)]+)\)$`),
			},
			// JavaScript/Node: at functionName (/path/file.js:123:45)
			"javascript": {
				regexp.MustCompile(`^\s*at\s+([^\s]+)\s+\(([^:]+):(\d+):(\d+)\)$`),
				regexp.MustCompile(`^\s*at\s+([^:]+):(\d+):(\d+)$`),
			},
		},
	}
}

// Parse attempts to parse a stack trace and detect its language
func (stp *StackTraceParser) Parse(stackTrace string) (*StackTrace, error) {
	if stackTrace == "" {
		return nil, fmt.Errorf("empty stack trace")
	}

	lines := strings.Split(stackTrace, "\n")

	// Try to detect language
	language := stp.detectLanguage(stackTrace)

	var frames []*Frame
	var errorMsg string

	switch language {
	case "go":
		frames, errorMsg = stp.parseGo(lines)
	case "python":
		frames, errorMsg = stp.parsePython(lines)
	case "java":
		frames, errorMsg = stp.parseJava(lines)
	case "javascript":
		frames, errorMsg = stp.parseJavaScript(lines)
	default:
		// Try all parsers
		frames, errorMsg = stp.parseGeneric(lines)
	}

	if len(frames) == 0 {
		return nil, fmt.Errorf("could not parse stack trace")
	}

	return &StackTrace{
		Frames:   frames,
		Language: language,
		Error:    errorMsg,
		Raw:      stackTrace,
	}, nil
}

// detectLanguage attempts to detect the language from stack trace format
func (stp *StackTraceParser) detectLanguage(stackTrace string) string {
	if strings.Contains(stackTrace, "goroutine") || regexp.MustCompile(`\S+\.go:\d+`).MatchString(stackTrace) {
		return "go"
	}
	if strings.Contains(stackTrace, "Traceback") || regexp.MustCompile(`File\s+"[^"]+\.py"`).MatchString(stackTrace) {
		return "python"
	}
	if regexp.MustCompile(`at\s+[a-zA-Z0-9_.]+\([^)]+\.java:\d+\)`).MatchString(stackTrace) {
		return "java"
	}
	if regexp.MustCompile(`at\s+.+\(.*\.js:\d+:\d+\)`).MatchString(stackTrace) {
		return "javascript"
	}
	return "unknown"
}

// parseGo parses Go stack traces
func (stp *StackTraceParser) parseGo(lines []string) ([]*Frame, string) {
	var frames []*Frame
	var errorMsg string

	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])

		// Skip empty lines and goroutine headers
		if line == "" || strings.HasPrefix(line, "goroutine") || strings.HasPrefix(line, "created by") {
			continue
		}

		// Check if this is an error message line
		if !strings.Contains(line, "(") && !strings.Contains(line, ":") && i == 0 {
			errorMsg = line
			continue
		}

		// Try to match function line
		funcMatch := regexp.MustCompile(`^(.+?)\((.*?)\)$`).FindStringSubmatch(line)
		if funcMatch != nil && i+1 < len(lines) {
			// Next line should be file:line
			nextLine := strings.TrimSpace(lines[i+1])
			fileMatch := regexp.MustCompile(`^(.+?):(\d+)(?:\s+\+0x[0-9a-f]+)?$`).FindStringSubmatch(nextLine)

			if fileMatch != nil {
				lineNum, _ := strconv.Atoi(fileMatch[2])

				// Extract package from function name
				funcName := funcMatch[1]
				pkgName := ""
				if idx := strings.LastIndex(funcName, "."); idx != -1 {
					pkgName = funcName[:idx]
					funcName = funcName[idx+1:]
				}

				frames = append(frames, &Frame{
					Function: funcName,
					File:     fileMatch[1],
					Line:     lineNum,
					Package:  pkgName,
					Raw:      line + "\n" + nextLine,
				})
				i++ // Skip next line as we've processed it
			}
		}
	}

	return frames, errorMsg
}

// parsePython parses Python stack traces
func (stp *StackTraceParser) parsePython(lines []string) ([]*Frame, string) {
	var frames []*Frame
	var errorMsg string

	for i := 0; i < len(lines); i++ {
		line := lines[i]

		// Match: File "/path/file.py", line 123, in function_name
		match := regexp.MustCompile(`^\s*File\s+"([^"]+)",\s+line\s+(\d+)(?:,\s+in\s+(.+))?$`).FindStringSubmatch(line)
		if match != nil {
			lineNum, _ := strconv.Atoi(match[2])
			funcName := match[3]
			if funcName == "" {
				funcName = "<module>"
			}

			frames = append(frames, &Frame{
				Function: strings.TrimSpace(funcName),
				File:     match[1],
				Line:     lineNum,
				Raw:      line,
			})
		}

		// Check for error message (usually last line)
		if i == len(lines)-1 && !strings.HasPrefix(line, "  ") {
			errorMsg = strings.TrimSpace(line)
		}
	}

	return frames, errorMsg
}

// parseJava parses Java stack traces
func (stp *StackTraceParser) parseJava(lines []string) ([]*Frame, string) {
	var frames []*Frame
	var errorMsg string

	for i, line := range lines {
		// Match: at com.example.Class.method(File.java:123)
		match := regexp.MustCompile(`^\s*at\s+([a-zA-Z0-9_.$]+)\.([a-zA-Z0-9_<>$]+)\(([^:]+):(\d+)\)$`).FindStringSubmatch(line)
		if match != nil {
			lineNum, _ := strconv.Atoi(match[4])

			frames = append(frames, &Frame{
				Function: match[2],
				File:     match[3],
				Line:     lineNum,
				Package:  match[1],
				Raw:      line,
			})
		}

		// First line is usually the exception
		if i == 0 && strings.Contains(line, "Exception") {
			errorMsg = strings.TrimSpace(line)
		}
	}

	return frames, errorMsg
}

// parseJavaScript parses JavaScript/Node.js stack traces
func (stp *StackTraceParser) parseJavaScript(lines []string) ([]*Frame, string) {
	var frames []*Frame
	var errorMsg string

	for i, line := range lines {
		// Match: at functionName (/path/file.js:123:45)
		match := regexp.MustCompile(`^\s*at\s+([^\s]+)\s+\(([^:]+):(\d+):(\d+)\)$`).FindStringSubmatch(line)
		if match != nil {
			lineNum, _ := strconv.Atoi(match[3])
			colNum, _ := strconv.Atoi(match[4])

			frames = append(frames, &Frame{
				Function: match[1],
				File:     match[2],
				Line:     lineNum,
				Column:   colNum,
				Raw:      line,
			})
			continue
		}

		// Match: at /path/file.js:123:45
		match2 := regexp.MustCompile(`^\s*at\s+([^:]+):(\d+):(\d+)$`).FindStringSubmatch(line)
		if match2 != nil {
			lineNum, _ := strconv.Atoi(match2[2])
			colNum, _ := strconv.Atoi(match2[3])

			frames = append(frames, &Frame{
				Function: "<anonymous>",
				File:     match2[1],
				Line:     lineNum,
				Column:   colNum,
				Raw:      line,
			})
		}

		// First line is usually the error
		if i == 0 && strings.Contains(line, "Error") {
			errorMsg = strings.TrimSpace(line)
		}
	}

	return frames, errorMsg
}

// parseGeneric attempts to parse using all patterns
func (stp *StackTraceParser) parseGeneric(lines []string) ([]*Frame, string) {
	// Try each parser
	if frames, err := stp.parseGo(lines); len(frames) > 0 {
		return frames, err
	}
	if frames, err := stp.parsePython(lines); len(frames) > 0 {
		return frames, err
	}
	if frames, err := stp.parseJava(lines); len(frames) > 0 {
		return frames, err
	}
	if frames, err := stp.parseJavaScript(lines); len(frames) > 0 {
		return frames, err
	}
	return nil, ""
}

// ExtractFrames is a convenience method to extract frames without full parsing
func (stp *StackTraceParser) ExtractFrames(stackTrace string) ([]*Frame, error) {
	st, err := stp.Parse(stackTrace)
	if err != nil {
		return nil, err
	}
	return st.Frames, nil
}

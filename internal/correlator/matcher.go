package correlator

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/yourusername/ddlog/internal/analyzer"
)

// Matcher handles matching stack frames to actual files
type Matcher struct{
	basePath       string
	fuzzyThreshold float64
}

// NewMatcher creates a new matcher
func NewMatcher(basePath string) *Matcher {
	return &Matcher{
		basePath:       basePath,
		fuzzyThreshold: 0.7,
	}
}

// MatchStackFrame attempts to match a stack frame to an actual file
func (m *Matcher) MatchStackFrame(frame *analyzer.Frame) (*FileLocation, error) {
	// Try exact match first
	if loc := m.tryExactMatch(frame.File); loc != nil && loc.Exists {
		loc.Line = frame.Line
		loc.Column = frame.Column
		return loc, nil
	}

	// Try relative path match
	if loc := m.tryRelativeMatch(frame.File); loc != nil && loc.Exists {
		loc.Line = frame.Line
		loc.Column = frame.Column
		return loc, nil
	}

	// Try filename match (search for the file by name)
	if loc := m.tryFilenameMatch(frame.File); loc != nil && loc.Exists {
		loc.Line = frame.Line
		loc.Column = frame.Column
		return loc, nil
	}

	// No match found
	return &FileLocation{
		Path:   frame.File,
		Line:   frame.Line,
		Column: frame.Column,
		Exists: false,
	}, nil
}

// tryExactMatch tries to match the file path exactly
func (m *Matcher) tryExactMatch(filePath string) *FileLocation {
	// Try as-is
	if m.fileExists(filePath) {
		return &FileLocation{
			Path:   filePath,
			Exists: true,
		}
	}

	// Try with base path prepended
	fullPath := filepath.Join(m.basePath, filePath)
	if m.fileExists(fullPath) {
		return &FileLocation{
			Path:   fullPath,
			Exists: true,
		}
	}

	return nil
}

// tryRelativeMatch tries different relative path combinations
func (m *Matcher) tryRelativeMatch(filePath string) *FileLocation {
	// Clean the path
	filePath = filepath.Clean(filePath)

	// Try removing leading slashes and common prefixes
	prefixes := []string{"/src/", "/app/", "/usr/local/", "/home/", "/opt/"}

	for _, prefix := range prefixes {
		if strings.HasPrefix(filePath, prefix) {
			relativePath := strings.TrimPrefix(filePath, prefix)
			fullPath := filepath.Join(m.basePath, relativePath)
			if m.fileExists(fullPath) {
				return &FileLocation{
					Path:   fullPath,
					Exists: true,
				}
			}
		}
	}

	// Try finding the file by its basename in the codebase
	return nil
}

// tryFilenameMatch searches for a file by its basename
func (m *Matcher) tryFilenameMatch(filePath string) *FileLocation {
	basename := filepath.Base(filePath)

	var foundPath string
	err := filepath.Walk(m.basePath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // Skip errors
		}

		if !info.IsDir() && filepath.Base(path) == basename {
			foundPath = path
			return filepath.SkipAll // Stop searching
		}

		return nil
	})

	if err == nil && foundPath != "" {
		return &FileLocation{
			Path:   foundPath,
			Exists: true,
		}
	}

	return nil
}

// fileExists checks if a file exists
func (m *Matcher) fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// ReadCodeAtLine reads the code at a specific line and returns context
func (m *Matcher) ReadCodeAtLine(filePath string, line int, contextLines int) (string, []string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", nil, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	var lines []string
	lineNum := 0

	for scanner.Scan() {
		lineNum++
		lines = append(lines, scanner.Text())
	}

	if err := scanner.Err(); err != nil {
		return "", nil, err
	}

	if line < 1 || line > len(lines) {
		return "", nil, fmt.Errorf("line %d out of range (file has %d lines)", line, len(lines))
	}

	// Get the target line
	targetLine := lines[line-1]

	// Get context
	start := line - contextLines - 1
	if start < 0 {
		start = 0
	}

	end := line + contextLines
	if end > len(lines) {
		end = len(lines)
	}

	context := lines[start:end]

	return targetLine, context, nil
}

// FuzzyMatchStrings calculates similarity between two strings
func (m *Matcher) FuzzyMatchStrings(s1, s2 string) float64 {
	// Simple Levenshtein-like similarity
	s1 = strings.ToLower(strings.TrimSpace(s1))
	s2 = strings.ToLower(strings.TrimSpace(s2))

	if s1 == s2 {
		return 1.0
	}

	// Calculate longest common substring
	lcs := m.longestCommonSubstring(s1, s2)
	maxLen := len(s1)
	if len(s2) > maxLen {
		maxLen = len(s2)
	}

	if maxLen == 0 {
		return 0.0
	}

	return float64(lcs) / float64(maxLen)
}

// longestCommonSubstring finds the length of the longest common substring
func (m *Matcher) longestCommonSubstring(s1, s2 string) int {
	if len(s1) == 0 || len(s2) == 0 {
		return 0
	}

	matrix := make([][]int, len(s1)+1)
	for i := range matrix {
		matrix[i] = make([]int, len(s2)+1)
	}

	maxLen := 0

	for i := 1; i <= len(s1); i++ {
		for j := 1; j <= len(s2); j++ {
			if s1[i-1] == s2[j-1] {
				matrix[i][j] = matrix[i-1][j-1] + 1
				if matrix[i][j] > maxLen {
					maxLen = matrix[i][j]
				}
			}
		}
	}

	return maxLen
}

package analyzer

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// CodeSearcher searches for patterns in code files
type CodeSearcher struct {
	basePath       string
	ignorePatterns []string
	maxDepth       int
}

// NewCodeSearcher creates a new code searcher
func NewCodeSearcher(basePath string) *CodeSearcher {
	return &CodeSearcher{
		basePath: basePath,
		ignorePatterns: []string{
			".git",
			"node_modules",
			"vendor",
			"venv",
			"__pycache__",
			".pytest_cache",
			"target",
			"build",
			"dist",
			"*.pyc",
			"*.class",
			"*.o",
			"*.so",
			"*.dylib",
		},
		maxDepth: 10,
	}
}

// WithIgnorePatterns sets custom ignore patterns
func (cs *CodeSearcher) WithIgnorePatterns(patterns []string) *CodeSearcher {
	cs.ignorePatterns = patterns
	return cs
}

// WithMaxDepth sets the maximum directory depth to search
func (cs *CodeSearcher) WithMaxDepth(depth int) *CodeSearcher {
	cs.maxDepth = depth
	return cs
}

// SearchError searches for error messages in the codebase
func (cs *CodeSearcher) SearchError(errorMsg string) ([]*Match, error) {
	// Clean up error message for searching
	cleanedError := cs.cleanErrorMessage(errorMsg)

	// Search for exact match first
	matches, err := cs.SearchPattern(regexp.QuoteMeta(cleanedError))
	if err != nil {
		return nil, err
	}

	// If no exact matches, try fuzzy search
	if len(matches) == 0 {
		// Extract key words from error (words with 4+ chars)
		words := cs.extractKeywords(cleanedError)
		if len(words) > 0 {
			// Search for any of the keywords
			pattern := strings.Join(words, "|")
			matches, err = cs.SearchPattern(pattern)
			if err != nil {
				return nil, err
			}

			// Adjust confidence for fuzzy matches
			for _, match := range matches {
				match.Confidence *= 0.7 // Lower confidence for fuzzy
			}
		}
	}

	return matches, nil
}

// SearchPattern searches for a regex pattern in code files
func (cs *CodeSearcher) SearchPattern(pattern string) ([]*Match, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("invalid pattern: %w", err)
	}

	var matches []*Match

	err = filepath.Walk(cs.basePath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // Skip files we can't access
		}

		// Check if we should ignore this path
		if cs.shouldIgnore(path, info) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		// Only search code files
		if !info.IsDir() && cs.isCodeFile(path) {
			fileMatches, err := cs.searchInFile(path, re)
			if err != nil {
				return nil // Skip files we can't read
			}
			matches = append(matches, fileMatches...)
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	return matches, nil
}

// FindFile finds files by name pattern
func (cs *CodeSearcher) FindFile(filename string) ([]string, error) {
	var files []string

	pattern := "*" + filename + "*"
	err := filepath.Walk(cs.basePath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}

		if cs.shouldIgnore(path, info) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		if !info.IsDir() {
			matched, _ := filepath.Match(pattern, filepath.Base(path))
			if matched {
				files = append(files, path)
			}
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	return files, nil
}

// searchInFile searches for pattern in a specific file
func (cs *CodeSearcher) searchInFile(filePath string, re *regexp.Regexp) ([]*Match, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var matches []*Match
	scanner := bufio.NewScanner(file)
	lineNum := 0
	var lines []string

	// Read all lines for context
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	// Search for pattern
	for i, line := range lines {
		lineNum = i + 1
		if re.MatchString(line) {
			// Extract context (2 lines before and after)
			context := cs.getContext(lines, i, 2)

			match := &Match{
				File:       filePath,
				Line:       lineNum,
				Content:    line,
				Context:    context,
				Confidence: 1.0, // Full confidence for exact match
			}

			matches = append(matches, match)
		}
	}

	return matches, nil
}

// getContext returns surrounding lines for context
func (cs *CodeSearcher) getContext(lines []string, index, count int) []string {
	start := index - count
	if start < 0 {
		start = 0
	}

	end := index + count + 1
	if end > len(lines) {
		end = len(lines)
	}

	return lines[start:end]
}

// shouldIgnore checks if a path should be ignored
func (cs *CodeSearcher) shouldIgnore(path string, info os.FileInfo) bool {
	name := info.Name()

	// Check against ignore patterns
	for _, pattern := range cs.ignorePatterns {
		if strings.HasPrefix(pattern, "*.") {
			// File extension pattern
			ext := pattern[1:]
			if strings.HasSuffix(name, ext) {
				return true
			}
		} else {
			// Directory or file name pattern
			if name == pattern || strings.Contains(path, "/"+pattern+"/") {
				return true
			}
		}
	}

	// Ignore hidden files/directories (except .gitignore)
	if strings.HasPrefix(name, ".") && name != ".gitignore" {
		return true
	}

	return false
}

// isCodeFile checks if a file is a code file based on extension
func (cs *CodeSearcher) isCodeFile(path string) bool {
	codeExtensions := []string{
		".go", ".py", ".java", ".js", ".ts", ".jsx", ".tsx",
		".c", ".cpp", ".h", ".hpp", ".cs", ".rb", ".php",
		".rs", ".swift", ".kt", ".scala", ".sh", ".bash",
	}

	ext := strings.ToLower(filepath.Ext(path))
	for _, codeExt := range codeExtensions {
		if ext == codeExt {
			return true
		}
	}

	return false
}

// cleanErrorMessage cleans up an error message for searching
func (cs *CodeSearcher) cleanErrorMessage(errorMsg string) string {
	// Remove common prefixes
	errorMsg = strings.TrimPrefix(errorMsg, "Error: ")
	errorMsg = strings.TrimPrefix(errorMsg, "error: ")
	errorMsg = strings.TrimPrefix(errorMsg, "ERROR: ")

	// Remove timestamps and IDs
	errorMsg = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`).ReplaceAllString(errorMsg, "")
	errorMsg = regexp.MustCompile(`\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`).ReplaceAllString(errorMsg, "")

	// Remove specific values that might vary
	errorMsg = regexp.MustCompile(`\d+(\.\d+)?`).ReplaceAllString(errorMsg, "")

	// Clean up whitespace
	errorMsg = strings.TrimSpace(errorMsg)

	return errorMsg
}

// extractKeywords extracts meaningful keywords from an error message
func (cs *CodeSearcher) extractKeywords(errorMsg string) []string {
	// Split into words
	words := strings.Fields(errorMsg)

	var keywords []string
	stopWords := map[string]bool{
		"the": true, "a": true, "an": true, "and": true, "or": true,
		"but": true, "in": true, "on": true, "at": true, "to": true,
		"for": true, "of": true, "with": true, "by": true, "from": true,
		"is": true, "was": true, "are": true, "were": true, "be": true,
		"been": true, "being": true, "have": true, "has": true, "had": true,
	}

	for _, word := range words {
		// Remove punctuation
		word = strings.Trim(word, ".,;:!?()[]{}\"'")
		word = strings.ToLower(word)

		// Only keep words with 4+ characters that aren't stop words
		if len(word) >= 4 && !stopWords[word] {
			keywords = append(keywords, regexp.QuoteMeta(word))
		}
	}

	return keywords
}

// GetBasePath returns the base path for code search
func (cs *CodeSearcher) GetBasePath() string {
	return cs.basePath
}

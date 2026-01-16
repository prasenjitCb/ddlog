package integration

import (
	"os"
	"strings"
	"testing"

	"github.com/yourusername/ddlog/internal/analyzer"
	"github.com/yourusername/ddlog/internal/correlator"
	"github.com/yourusername/ddlog/pkg/models"
)

func TestCorrelateCommand(t *testing.T) {
	// Create temp code directory
	tmpDir, err := os.MkdirTemp("", "ddlog-correlate-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create sample Go code with various patterns
	setupTestCode(t, tmpDir)

	t.Run("BasicErrorCorrelation", func(t *testing.T) {
		corr := correlator.NewCorrelator(tmpDir)

		// Create log with error message
		log := &models.LogEntry{
			ID:      "log-1",
			Message: "database connection failed",
			Status:  "error",
			Service: "api",
		}

		opts := correlator.CorrelationOptions{
			BasePath:       tmpDir,
			MaxMatches:     10,
			IncludeContext: true,
			ContextLines:   3,
		}

		result, err := corr.CorrelateLog(log, opts)
		if err != nil {
			t.Fatalf("Correlation failed: %v", err)
		}

		if len(result.CodeMatches) == 0 {
			t.Error("Expected to find code matches")
		}

		// Verify match contains expected file
		found := false
		for _, match := range result.CodeMatches {
			if strings.Contains(match.FilePath, "database.go") {
				found = true
				if match.Line == 0 {
					t.Error("Expected non-zero line number")
				}
				if match.Confidence == 0 {
					t.Error("Expected non-zero confidence score")
				}
			}
		}

		if !found {
			t.Error("Expected to find match in database.go")
		}
	})

	t.Run("StackTraceCorrelation", func(t *testing.T) {
		corr := correlator.NewCorrelator(tmpDir)

		// Create log with stack trace
		stackTrace := `panic: runtime error
	at main.ProcessRequest (main.go:15)
	at handler.HandleHTTP (handler.go:42)
	at server.ServeHTTP (server.go:100)`

		log := &models.LogEntry{
			ID:         "log-2",
			Message:    "Application panic",
			Status:     "error",
			Service:    "api",
			StackTrace: stackTrace,
		}

		opts := correlator.CorrelationOptions{
			BasePath:       tmpDir,
			MaxMatches:     10,
			IncludeContext: true,
			ContextLines:   5,
		}

		result, err := corr.CorrelateLog(log, opts)
		if err != nil {
			t.Fatalf("Correlation failed: %v", err)
		}

		if len(result.CodeMatches) == 0 {
			t.Error("Expected code matches from stack trace")
		}

		// Verify we found the main.go file
		foundMain := false
		for _, match := range result.CodeMatches {
			if strings.Contains(match.FilePath, "main.go") {
				foundMain = true
				if match.Function != "ProcessRequest" && match.Function != "" {
					t.Logf("Found function: %s", match.Function)
				}
			}
		}

		if !foundMain {
			t.Error("Expected to correlate main.go from stack trace")
		}
	})

	t.Run("CodeSearcher", func(t *testing.T) {
		searcher := analyzer.NewCodeSearcher(tmpDir)

		// Search for error pattern
		matches, err := searcher.SearchError("database connection failed")
		if err != nil {
			t.Fatalf("SearchError failed: %v", err)
		}

		if len(matches) == 0 {
			t.Error("Expected to find error message in code")
		}

		// Verify match details
		match := matches[0]
		if !strings.Contains(match.File, "database.go") {
			t.Errorf("Expected match in database.go, got %s", match.File)
		}

		if match.Line == 0 {
			t.Error("Expected non-zero line number")
		}

		if match.Content == "" {
			t.Error("Expected content in match")
		}
	})

	t.Run("CodeSearchPattern", func(t *testing.T) {
		searcher := analyzer.NewCodeSearcher(tmpDir)

		// Search for function pattern
		matches, err := searcher.SearchPattern(`func \w+Connect`)
		if err != nil {
			t.Fatalf("SearchPattern failed: %v", err)
		}

		if len(matches) == 0 {
			t.Error("Expected to find Connect functions")
		}

		// Verify we found DBConnect
		foundDBConnect := false
		for _, match := range matches {
			if strings.Contains(match.Content, "DBConnect") {
				foundDBConnect = true
			}
		}

		if !foundDBConnect {
			t.Error("Expected to find DBConnect function")
		}
	})

	t.Run("ASTAnalysis", func(t *testing.T) {
		astAnalyzer := analyzer.NewASTAnalyzer(tmpDir)

		// Analyze a specific function
		funcInfo, err := astAnalyzer.AnalyzeFunction(tmpDir+"/database.go", "DBConnect")
		if err != nil {
			t.Fatalf("AnalyzeFunction failed: %v", err)
		}

		if funcInfo == nil {
			t.Fatal("Expected function info")
		}

		if funcInfo.Name != "DBConnect" {
			t.Errorf("Expected function name 'DBConnect', got '%s'", funcInfo.Name)
		}

		if funcInfo.StartLine == 0 || funcInfo.EndLine == 0 {
			t.Error("Expected valid line numbers")
		}

		if funcInfo.EndLine <= funcInfo.StartLine {
			t.Error("Expected EndLine to be greater than StartLine")
		}

		// Check for return type
		if len(funcInfo.Returns) == 0 {
			t.Error("Expected return types")
		}

		// Check for function calls
		if len(funcInfo.Calls) == 0 {
			t.Log("Warning: Expected function to make calls")
		}
	})

	t.Run("CallGraphGeneration", func(t *testing.T) {
		astAnalyzer := analyzer.NewASTAnalyzer(tmpDir)

		// Build call graph from entry point
		callGraph, err := astAnalyzer.GetCallGraph("main.ProcessRequest", 2)
		if err != nil {
			t.Fatalf("GetCallGraph failed: %v", err)
		}

		if callGraph == nil {
			t.Fatal("Expected call graph")
		}

		if callGraph.EntryPoint != "main.ProcessRequest" {
			t.Errorf("Expected entry point 'main.ProcessRequest', got '%s'", callGraph.EntryPoint)
		}

		if len(callGraph.Functions) == 0 {
			t.Error("Expected functions in call graph")
		}

		// Verify entry function exists
		if _, found := callGraph.Functions["ProcessRequest"]; !found {
			// Try with full name
			if _, found := callGraph.Functions["main.ProcessRequest"]; !found {
				t.Error("Expected to find ProcessRequest in call graph functions")
			}
		}

		// Verify edges exist if there are function calls
		if len(callGraph.Edges) == 0 {
			t.Log("No edges found - function may not call other functions")
		}
	})

	t.Run("MultiLanguageStackTrace", func(t *testing.T) {
		testCases := []struct {
			name       string
			stackTrace string
			language   string
		}{
			{
				name: "Go",
				stackTrace: `panic: test
	at main.go:42 main.Process()
	at handler.go:15 handler.Handle()`,
				language: "go",
			},
			{
				name: "Python",
				stackTrace: `Traceback (most recent call last):
  File "main.py", line 42, in process
    result = compute()
  File "compute.py", line 15, in compute
    raise ValueError("error")`,
				language: "python",
			},
			{
				name: "Java",
				stackTrace: `Exception in thread "main" java.lang.RuntimeException
	at com.example.Main.process(Main.java:42)
	at com.example.Handler.handle(Handler.java:15)`,
				language: "java",
			},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				parser := analyzer.NewStackTraceParser()
				trace, err := parser.Parse(tc.stackTrace)
				if err != nil {
					t.Fatalf("Failed to parse %s stack trace: %v", tc.language, err)
				}

				if len(trace.Frames) == 0 {
					t.Errorf("Expected frames in %s stack trace", tc.language)
				}

				// Verify first frame has required fields
				frame := trace.Frames[0]
				if frame.File == "" {
					t.Error("Expected file in frame")
				}
				if frame.Line == 0 {
					t.Error("Expected line number in frame")
				}
			})
		}
	})

	t.Run("ConfidenceScoring", func(t *testing.T) {
		corr := correlator.NewCorrelator(tmpDir)

		// Test exact match (should have high confidence)
		exactLog := &models.LogEntry{
			ID:      "log-exact",
			Message: "return fmt.Errorf(\"database connection failed\")",
			Status:  "error",
			Service: "api",
		}

		opts := correlator.CorrelationOptions{
			BasePath:       tmpDir,
			MaxMatches:     5,
			IncludeContext: true,
			ContextLines:   2,
		}

		exactResult, err := corr.CorrelateLog(exactLog, opts)
		if err != nil {
			t.Fatalf("Exact correlation failed: %v", err)
		}

		// Test partial match (should have lower confidence)
		partialLog := &models.LogEntry{
			ID:      "log-partial",
			Message: "connection failed",
			Status:  "error",
			Service: "api",
		}

		partialResult, err := corr.CorrelateLog(partialLog, opts)
		if err != nil {
			t.Fatalf("Partial correlation failed: %v", err)
		}

		// Compare scores (exact should be higher)
		if len(exactResult.CodeMatches) > 0 && len(partialResult.CodeMatches) > 0 {
			exactScore := exactResult.CodeMatches[0].Confidence
			partialScore := partialResult.CodeMatches[0].Confidence

			if exactScore <= partialScore {
				t.Errorf("Expected exact match confidence (%.2f) to be higher than partial (%.2f)",
					exactScore, partialScore)
			}

			// Exact match should have high confidence
			if exactScore < 0.8 {
				t.Errorf("Expected high confidence for exact match, got %.2f", exactScore)
			}
		}
	})

	t.Run("GitignoreRespect", func(t *testing.T) {
		// Create .gitignore
		gitignore := tmpDir + "/.gitignore"
		gitignoreContent := `vendor/
node_modules/
*.log
.cache/
`
		if err := os.WriteFile(gitignore, []byte(gitignoreContent), 0644); err != nil {
			t.Fatalf("Failed to create .gitignore: %v", err)
		}

		// Create ignored directory and file
		vendorDir := tmpDir + "/vendor"
		if err := os.MkdirAll(vendorDir, 0755); err != nil {
			t.Fatalf("Failed to create vendor dir: %v", err)
		}

		ignoredFile := vendorDir + "/ignored.go"
		if err := os.WriteFile(ignoredFile, []byte("package vendor\n// Should be ignored"), 0644); err != nil {
			t.Fatalf("Failed to create ignored file: %v", err)
		}

		// Search should not include ignored files
		searcher := analyzer.NewCodeSearcher(tmpDir)
		matches, err := searcher.SearchPattern("Should be ignored")
		if err != nil {
			t.Fatalf("Search failed: %v", err)
		}

		// Verify ignored file is not in results
		for _, match := range matches {
			if strings.Contains(match.File, "vendor/") {
				t.Error("Expected .gitignore to exclude vendor/ directory")
			}
		}
	})
}

// setupTestCode creates sample code files for testing
func setupTestCode(t *testing.T, dir string) {
	files := map[string]string{
		"main.go": `package main

import (
	"fmt"
	"net/http"
)

func main() {
	http.HandleFunc("/api", ProcessRequest)
	http.ListenAndServe(":8080", nil)
}

func ProcessRequest(w http.ResponseWriter, r *http.Request) {
	db, err := DBConnect()
	if err != nil {
		fmt.Fprintf(w, "Error: %v", err)
		return
	}
	defer db.Close()
}
`,
		"database.go": `package main

import (
	"database/sql"
	"fmt"
)

func DBConnect() (*sql.DB, error) {
	db, err := sql.Open("postgres", "connection-string")
	if err != nil {
		return nil, fmt.Errorf("database connection failed: %w", err)
	}
	return db, nil
}

func Query(db *sql.DB, query string) error {
	_, err := db.Exec(query)
	if err != nil {
		return fmt.Errorf("query execution failed: %w", err)
	}
	return nil
}
`,
		"handler.go": `package main

import (
	"fmt"
	"net/http"
)

func HandleHTTP(w http.ResponseWriter, r *http.Request) {
	result := ProcessData(r)
	fmt.Fprintf(w, "Result: %v", result)
}

func ProcessData(r *http.Request) string {
	// Process request data
	return "processed"
}
`,
		"server.go": `package main

import "net/http"

func ServeHTTP(w http.ResponseWriter, r *http.Request) {
	HandleHTTP(w, r)
}
`,
	}

	for filename, content := range files {
		filepath := dir + "/" + filename
		if err := os.WriteFile(filepath, []byte(content), 0644); err != nil {
			t.Fatalf("Failed to create %s: %v", filename, err)
		}
	}
}

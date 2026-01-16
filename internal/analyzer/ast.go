package analyzer

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

// ASTAnalyzer analyzes Go code using AST
type ASTAnalyzer struct {
	basePath string
	fset     *token.FileSet
}

// NewASTAnalyzer creates a new AST analyzer
func NewASTAnalyzer(basePath string) *ASTAnalyzer {
	return &ASTAnalyzer{
		basePath: basePath,
		fset:     token.NewFileSet(),
	}
}

// AnalyzeFunction analyzes a specific function in a Go file
func (a *ASTAnalyzer) AnalyzeFunction(file, functionName string) (*FunctionInfo, error) {
	// Parse the file
	node, err := parser.ParseFile(a.fset, file, nil, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("failed to parse file: %w", err)
	}

	// Find the function
	var funcInfo *FunctionInfo
	ast.Inspect(node, func(n ast.Node) bool {
		if fn, ok := n.(*ast.FuncDecl); ok {
			if fn.Name.Name == functionName {
				funcInfo = a.extractFunctionInfo(file, fn)
				return false // Stop inspection
			}
		}
		return true
	})

	if funcInfo == nil {
		return nil, fmt.Errorf("function %s not found in %s", functionName, file)
	}

	return funcInfo, nil
}

// FindReferences finds all references to a symbol (function, type, variable)
func (a *ASTAnalyzer) FindReferences(symbol string) ([]*Match, error) {
	var matches []*Match

	// Walk through all Go files in the base path
	err := filepath.Walk(a.basePath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}

		// Only analyze Go files
		if !info.IsDir() && strings.HasSuffix(path, ".go") {
			fileMatches := a.findReferencesInFile(path, symbol)
			matches = append(matches, fileMatches...)
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	return matches, nil
}

// GetCallGraph builds a call graph starting from an entry point
func (a *ASTAnalyzer) GetCallGraph(entryPoint string, depth int) (*CallGraph, error) {
	graph := &CallGraph{
		EntryPoint: entryPoint,
		Functions:  make(map[string]*FunctionInfo),
		Edges:      make([][2]string, 0),
	}

	// Parse the entry point to get file and function
	parts := strings.Split(entryPoint, ":")
	if len(parts) != 2 {
		return nil, fmt.Errorf("entry point should be in format file:function")
	}

	file, function := parts[0], parts[1]

	// Build the call graph recursively
	visited := make(map[string]bool)
	if err := a.buildCallGraph(file, function, depth, graph, visited); err != nil {
		return nil, err
	}

	return graph, nil
}

// extractFunctionInfo extracts information from a function declaration
func (a *ASTAnalyzer) extractFunctionInfo(file string, fn *ast.FuncDecl) *FunctionInfo {
	info := &FunctionInfo{
		Name:       fn.Name.Name,
		File:       file,
		StartLine:  a.fset.Position(fn.Pos()).Line,
		EndLine:    a.fset.Position(fn.End()).Line,
		Parameters: make([]string, 0),
		Returns:    make([]string, 0),
		Calls:      make([]string, 0),
	}

	// Extract parameters
	if fn.Type.Params != nil {
		for _, field := range fn.Type.Params.List {
			for _, name := range field.Names {
				info.Parameters = append(info.Parameters, name.Name)
			}
		}
	}

	// Extract return types
	if fn.Type.Results != nil {
		for _, field := range fn.Type.Results.List {
			if ident, ok := field.Type.(*ast.Ident); ok {
				info.Returns = append(info.Returns, ident.Name)
			}
		}
	}

	// Extract function calls within the body
	if fn.Body != nil {
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if fun, ok := call.Fun.(*ast.Ident); ok {
					info.Calls = append(info.Calls, fun.Name)
				} else if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
					info.Calls = append(info.Calls, sel.Sel.Name)
				}
			}
			return true
		})
	}

	return info
}

// findReferencesInFile finds references to a symbol in a specific file
func (a *ASTAnalyzer) findReferencesInFile(file, symbol string) []*Match {
	var matches []*Match

	node, err := parser.ParseFile(a.fset, file, nil, 0)
	if err != nil {
		return matches
	}

	ast.Inspect(node, func(n ast.Node) bool {
		if ident, ok := n.(*ast.Ident); ok {
			if ident.Name == symbol {
				pos := a.fset.Position(ident.Pos())
				matches = append(matches, &Match{
					File:       file,
					Line:       pos.Line,
					Column:     pos.Column,
					Confidence: 1.0,
				})
			}
		}
		return true
	})

	return matches
}

// buildCallGraph recursively builds the call graph
func (a *ASTAnalyzer) buildCallGraph(file, function string, depth int, graph *CallGraph, visited map[string]bool) error {
	if depth == 0 {
		return nil
	}

	key := file + ":" + function
	if visited[key] {
		return nil
	}
	visited[key] = true

	// Analyze the function
	funcInfo, err := a.AnalyzeFunction(file, function)
	if err != nil {
		return nil // Skip if we can't analyze
	}

	graph.Functions[key] = funcInfo

	// Process called functions
	for _, calledFunc := range funcInfo.Calls {
		// Try to find the called function in the same file first
		calledKey := file + ":" + calledFunc
		graph.Edges = append(graph.Edges, [2]string{key, calledKey})

		// Recursively analyze called functions
		a.buildCallGraph(file, calledFunc, depth-1, graph, visited)
	}

	return nil
}

// AnalyzePackage analyzes all functions in a Go package
func (a *ASTAnalyzer) AnalyzePackage(pkgPath string) (map[string]*FunctionInfo, error) {
	functions := make(map[string]*FunctionInfo)

	pkgs, err := parser.ParseDir(a.fset, pkgPath, nil, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("failed to parse package: %w", err)
	}

	for _, pkg := range pkgs {
		for filename, file := range pkg.Files {
			ast.Inspect(file, func(n ast.Node) bool {
				if fn, ok := n.(*ast.FuncDecl); ok {
					key := filename + ":" + fn.Name.Name
					functions[key] = a.extractFunctionInfo(filename, fn)
				}
				return true
			})
		}
	}

	return functions, nil
}

// FindFunctionByLine finds the function that contains a specific line in a file
func (a *ASTAnalyzer) FindFunctionByLine(file string, line int) (*FunctionInfo, error) {
	node, err := parser.ParseFile(a.fset, file, nil, 0)
	if err != nil {
		return nil, fmt.Errorf("failed to parse file: %w", err)
	}

	var foundFunc *FunctionInfo
	ast.Inspect(node, func(n ast.Node) bool {
		if fn, ok := n.(*ast.FuncDecl); ok {
			startLine := a.fset.Position(fn.Pos()).Line
			endLine := a.fset.Position(fn.End()).Line

			if line >= startLine && line <= endLine {
				foundFunc = a.extractFunctionInfo(file, fn)
				return false
			}
		}
		return true
	})

	if foundFunc == nil {
		return nil, fmt.Errorf("no function found at line %d in %s", line, file)
	}

	return foundFunc, nil
}

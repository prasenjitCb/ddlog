package tracer

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// CodeWalker analyzes source code to find service dependencies
type CodeWalker struct {
	basePath    string
	fset        *token.FileSet
	references  []*CodeReference
	verbose     bool
}

// NewCodeWalker creates a new code walker
func NewCodeWalker(basePath string, verbose bool) *CodeWalker {
	return &CodeWalker{
		basePath:   basePath,
		fset:       token.NewFileSet(),
		references: make([]*CodeReference, 0),
		verbose:    verbose,
	}
}

// FindServiceCalls walks the code to find service call references
func (cw *CodeWalker) FindServiceCalls() ([]*CodeReference, error) {
	if cw.verbose {
		fmt.Printf("Walking code in %s...\n", cw.basePath)
	}

	err := filepath.Walk(cw.basePath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}

		// Only analyze Go files
		if !info.IsDir() && strings.HasSuffix(path, ".go") {
			if err := cw.analyzeFile(path); err != nil && cw.verbose {
				fmt.Printf("Warning: failed to analyze %s: %v\n", path, err)
			}
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	return cw.references, nil
}

// analyzeFile parses a Go file and extracts service call references
func (cw *CodeWalker) analyzeFile(filePath string) error {
	node, err := parser.ParseFile(cw.fset, filePath, nil, parser.ParseComments)
	if err != nil {
		return err
	}

	// Walk the AST
	ast.Inspect(node, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			// Check for HTTP client calls
			cw.checkHTTPCall(filePath, x)

			// Check for gRPC calls
			cw.checkGRPCCall(filePath, x)

			// Check for message queue calls
			cw.checkMessageQueueCall(filePath, x)

		case *ast.BasicLit:
			// Check string literals for URLs
			if x.Kind == token.STRING {
				cw.checkURLLiteral(filePath, x)
			}
		}
		return true
	})

	return nil
}

// checkHTTPCall checks if a call expression is an HTTP client call
func (cw *CodeWalker) checkHTTPCall(file string, call *ast.CallExpr) {
	// Look for http.Get, http.Post, client.Do, etc.
	var funcName string
	var receiver string

	switch fun := call.Fun.(type) {
	case *ast.SelectorExpr:
		funcName = fun.Sel.Name
		if ident, ok := fun.X.(*ast.Ident); ok {
			receiver = ident.Name
		}
	case *ast.Ident:
		funcName = fun.Name
	}

	// Check if it's an HTTP method
	httpMethods := []string{"Get", "Post", "Put", "Delete", "Patch", "Head", "Do"}
	isHTTPCall := false
	for _, method := range httpMethods {
		if funcName == method && (receiver == "http" || receiver == "client" || receiver == "Client") {
			isHTTPCall = true
			break
		}
	}

	if !isHTTPCall {
		return
	}

	// Try to extract URL from arguments
	if len(call.Args) > 0 {
		if lit, ok := call.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
			url := strings.Trim(lit.Value, `"`)
			ref := cw.parseURL(url)
			if ref != nil {
				ref.File = file
				ref.Line = cw.fset.Position(call.Pos()).Line
				ref.Method = strings.ToUpper(funcName)
				ref.Protocol = "http"
				ref.Confidence = 0.9
				cw.references = append(cw.references, ref)
			}
		}
	}
}

// checkGRPCCall checks if a call expression is a gRPC call
func (cw *CodeWalker) checkGRPCCall(file string, call *ast.CallExpr) {
	// Look for grpc.Dial, NewClient patterns
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
		funcName := sel.Sel.Name

		// Common gRPC patterns
		if strings.Contains(funcName, "Dial") || strings.HasPrefix(funcName, "New") {
			if len(call.Args) > 0 {
				if lit, ok := call.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
					target := strings.Trim(lit.Value, `"`)

					// Check if it looks like a gRPC target (host:port)
					if regexp.MustCompile(`^[a-zA-Z0-9\-\.]+:\d+$`).MatchString(target) {
						parts := strings.Split(target, ":")
						ref := &CodeReference{
							File:       file,
							Line:       cw.fset.Position(call.Pos()).Line,
							Service:    parts[0],
							Method:     funcName,
							Protocol:   "grpc",
							Confidence: 0.8,
						}
						cw.references = append(cw.references, ref)
					}
				}
			}
		}
	}
}

// checkMessageQueueCall checks for message queue operations
func (cw *CodeWalker) checkMessageQueueCall(file string, call *ast.CallExpr) {
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
		funcName := sel.Sel.Name

		// Kafka patterns
		kafkaOps := []string{"Publish", "Produce", "Send", "Subscribe", "Consume"}
		for _, op := range kafkaOps {
			if strings.Contains(funcName, op) {
				// Try to extract topic name
				for _, arg := range call.Args {
					if lit, ok := arg.(*ast.BasicLit); ok && lit.Kind == token.STRING {
						topic := strings.Trim(lit.Value, `"`)
						if len(topic) > 0 {
							ref := &CodeReference{
								File:       file,
								Line:       cw.fset.Position(call.Pos()).Line,
								Service:    "kafka",
								Endpoint:   topic,
								Method:     strings.ToUpper(op),
								Protocol:   "kafka",
								Confidence: 0.7,
							}
							cw.references = append(cw.references, ref)
						}
					}
				}
			}
		}
	}
}

// checkURLLiteral checks string literals for URLs
func (cw *CodeWalker) checkURLLiteral(file string, lit *ast.BasicLit) {
	url := strings.Trim(lit.Value, `"`)

	// Check if it looks like a URL
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return
	}

	ref := cw.parseURL(url)
	if ref != nil {
		ref.File = file
		ref.Line = cw.fset.Position(lit.Pos()).Line
		ref.Protocol = "http"
		ref.Confidence = 0.6 // Lower confidence for string literals
		cw.references = append(cw.references, ref)
	}
}

// parseURL extracts service and endpoint from a URL string
func (cw *CodeWalker) parseURL(url string) *CodeReference {
	// Remove protocol
	url = strings.TrimPrefix(url, "http://")
	url = strings.TrimPrefix(url, "https://")

	// Split into host and path
	parts := strings.SplitN(url, "/", 2)
	if len(parts) == 0 {
		return nil
	}

	host := parts[0]
	path := "/"
	if len(parts) > 1 {
		path = "/" + parts[1]
	}

	// Remove port from host
	host = strings.Split(host, ":")[0]

	// Skip localhost and IP addresses for service mapping
	if host == "localhost" || host == "127.0.0.1" {
		return nil
	}

	// Skip if it looks like a variable
	if strings.Contains(host, "%") || strings.Contains(host, "$") || strings.Contains(host, "{") {
		return nil
	}

	return &CodeReference{
		Service:  host,
		Endpoint: path,
	}
}

// FindServiceByEndpoint searches code for where a specific endpoint is defined
func (cw *CodeWalker) FindServiceByEndpoint(endpoint string) ([]*CodeReference, error) {
	matches := make([]*CodeReference, 0)

	err := filepath.Walk(cw.basePath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}

		if !info.IsDir() && strings.HasSuffix(path, ".go") {
			node, err := parser.ParseFile(cw.fset, path, nil, 0)
			if err != nil {
				return nil
			}

			// Look for route definitions
			ast.Inspect(node, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					// Check for route registration patterns
					// e.g., router.GET("/path", handler)
					if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
						methods := []string{"GET", "POST", "PUT", "DELETE", "PATCH", "Handle", "HandleFunc"}
						for _, method := range methods {
							if sel.Sel.Name == method && len(call.Args) > 0 {
								if lit, ok := call.Args[0].(*ast.BasicLit); ok {
									path := strings.Trim(lit.Value, `"`)
									if path == endpoint || strings.HasPrefix(endpoint, path) {
										ref := &CodeReference{
											File:       path,
											Line:       cw.fset.Position(call.Pos()).Line,
											Endpoint:   path,
											Method:     method,
											Protocol:   "http",
											Confidence: 0.9,
										}
										matches = append(matches, ref)
									}
								}
							}
						}
					}
				}
				return true
			})
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	return matches, nil
}

package analyzer

// Frame represents a single frame in a stack trace
type Frame struct {
	Function string `json:"function"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	Column   int    `json:"column,omitempty"`
	Package  string `json:"package,omitempty"`
	Raw      string `json:"raw"` // Original line from stack trace
}

// StackTrace represents a parsed stack trace
type StackTrace struct {
	Frames   []*Frame `json:"frames"`
	Language string   `json:"language"` // go, python, java, javascript, etc.
	Error    string   `json:"error,omitempty"`
	Raw      string   `json:"raw"` // Original stack trace text
}

// Match represents a code search result
type Match struct {
	File       string   `json:"file"`
	Line       int      `json:"line"`
	Column     int      `json:"column,omitempty"`
	Content    string   `json:"content"`
	Context    []string `json:"context,omitempty"` // Surrounding lines
	Confidence float64  `json:"confidence"`        // 0.0 to 1.0
}

// FunctionInfo represents analyzed function information (for AST analysis)
type FunctionInfo struct {
	Name       string   `json:"name"`
	File       string   `json:"file"`
	StartLine  int      `json:"start_line"`
	EndLine    int      `json:"end_line"`
	Parameters []string `json:"parameters"`
	Returns    []string `json:"returns"`
	Calls      []string `json:"calls"` // Functions called within this function
}

// CallGraph represents a function call graph
type CallGraph struct {
	EntryPoint string                  `json:"entry_point"`
	Functions  map[string]*FunctionInfo `json:"functions"`
	Edges      [][2]string             `json:"edges"` // [caller, callee] pairs
}

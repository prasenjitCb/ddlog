# ddlog - Datadog Log Analysis CLI with Claude AI

A powerful Go CLI tool for intelligent Datadog log analysis with Claude AI integration.

## Features

### Phase 1: Search & Analysis ✅
- **Datadog Integration**: Search and analyze logs using the Datadog Logs API v2
- **Local Caching**: Fast query results with intelligent TTL-based caching
- **Flexible Querying**: Query builder with time ranges, service filters, and more
- **Multiple Output Formats**: Table and JSON output support
- **Color-Coded Results**: Easy-to-read color-coded log status

### Phase 2: Code Correlation ✅
- **Multi-Language Stack Trace Parsing**: Supports Go, Python, Java, and JavaScript
- **Intelligent Code Matching**: Automatically finds source files from stack traces
- **Error Message Search**: Searches codebase for error messages from logs
- **Code Context Display**: Shows code snippets with surrounding context
- **Confidence Scoring**: Scores correlation matches for relevance

### Phase 3: Claude AI Integration ✅
- **Root Cause Analysis**: AI-powered identification of issue causes
- **Fix Recommendations**: Specific, actionable suggestions with code examples
- **Evidence-Based Analysis**: Links findings to logs, stack traces, and code
- **Severity Assessment**: Automatic categorization of issue severity
- **Service Impact Analysis**: Understanding of downstream effects

### Phase 4: Advanced Features ✅
- **AST-Based Code Analysis**: Deep Go code analysis with function inspection
- **Claude Agent Mode**: Autonomous multi-step analysis with code correlation
- **Call Graph Generation**: Understand function relationships and error propagation
- **Correlate Command**: Find error messages in codebase with AST analysis

### Phase 5: Multi-Service Analysis ✅
- **Service Dependency Mapping**: Automatic detection of service-to-service calls
- **Log-Based Tracing**: Extract dependencies from HTTP, gRPC, Kafka, and database calls
- **Code Analysis**: Static analysis to find hardcoded service references
- **Multiple Export Formats**: JSON, DOT (Graphviz), Mermaid, and human-readable text
- **Dependency Visualization**: Generate visual dependency graphs
- **Service Statistics**: Detailed metrics for each service and its dependencies

### Phase 6: Git Integration ✅
- **Remote Repository Cloning**: Automatically clone and cache git repositories
- **Smart Caching**: Reuse cloned repositories to avoid redundant clones
- **Authentication Support**: HTTPS tokens and SSH key authentication
- **Cache Management**: Commands to view, list, and clean cached data
- **Repository Metadata**: Track commits, branches, and repository information

### Phase 7: Deep Analysis Mode ✅
- **APM Integration**: Query APM traces and correlate with logs for request flow analysis
- **Metrics Analysis**: Check service health, error rates, and latency percentiles
- **Service Discovery**: Auto-discover microservice dependencies from codebase
- **Git History Correlation**: Analyze recent commits, blame lines, and deployment history
- **Multi-Dimensional Investigation**: Autonomous analysis across logs, traces, metrics, and code
- **Cost Tracking**: Real-time tracking of Claude API costs and Datadog API usage
- **Extended Agent Mode**: Up to 20 autonomous steps for comprehensive root cause analysis
- **8 New Agent Actions**: APM queries, metrics, service health, git history, deployments, and more

### Coming Soon
- Additional features and enhancements based on user feedback

## Installation

### Build from Source

```bash
# Clone the repository
cd ddlog

# Install dependencies
go mod download

# Build the binary
make build

# Or install to GOPATH/bin
make install
```

## Configuration

### Required Environment Variables

```bash
# Datadog (required)
export DD_API_KEY="your-datadog-api-key"
export DD_APP_KEY="your-datadog-app-key"

# AI Provider (choose one):

# Option 1: Direct Anthropic API
export ANTHROPIC_API_KEY="your-claude-api-key"

# Option 2: AWS Bedrock (for SSO/enterprise users)
export USE_BEDROCK=true
export AWS_PROFILE="your-sso-profile"  # or use aws configure sso
export AWS_REGION="us-east-1"          # optional, defaults to us-east-1

# Optional: Git authentication for private repositories
export GITHUB_TOKEN="your-github-token"
export GITLAB_TOKEN="your-gitlab-token"
export GIT_SSH_KEY="/path/to/ssh/key"
```

### AWS Bedrock Setup (Alternative to Anthropic API)

If you're using AWS with SSO or don't have a direct Anthropic API key, you can use AWS Bedrock:

```bash
# Configure AWS SSO (one-time setup)
aws configure sso

# Login to AWS SSO
aws sso login --profile your-profile-name

# Set environment variables
export USE_BEDROCK=true
export AWS_PROFILE="your-profile-name"

# Now you can use ddlog without ANTHROPIC_API_KEY
ddlog analyze --query "status:error" --from 1h
```

The tool will automatically use Bedrock if:
- `USE_BEDROCK=true` is set, OR
- `ANTHROPIC_API_KEY` is not set AND AWS credentials are configured

### Optional Environment Variables

```bash
export DD_SITE="datadoghq.com"                    # Datadog site (default: datadoghq.com)
export DDLOG_CACHE_DIR="~/.cache/ddlog"           # Cache directory
export DDLOG_CACHE_TTL="1h"                       # Cache TTL (default: 1h)
```

## Usage

### Search Logs

```bash
# Search for errors in the last hour
ddlog search --query "status:error" --from 1h

# Search for specific service
ddlog search --service api --status error --limit 50

# Search with custom time range
ddlog search --query "failed" --from "2024-01-01T00:00:00Z" --to "2024-01-01T23:59:59Z"

# Output as JSON
ddlog search --query "status:error" --output json

# Disable caching
ddlog search --query "status:error" --no-cache
```

### Trace Analysis & Code Correlation

```bash
# Analyze a specific log with stack trace
ddlog trace --log-id abc123 --code-path ./myapp

# Find and analyze logs with stack traces
ddlog trace --query "service:api status:error" --code-path ./backend

# Output correlation results as JSON
ddlog trace --query "status:error" --code-path ./app --output json

# Analyze with verbose output
ddlog trace -v --query "panic" --code-path ./src
```

### AI-Powered Analysis with Claude

```bash
# Basic AI analysis of recent errors
ddlog analyze --query "service:api status:error" --from 1h

# Analyze with code correlation for better context
ddlog analyze --query "status:error" --code-path ./backend

# Agent mode for autonomous multi-step analysis
ddlog analyze --query "status:error" --mode agent --code-path ./backend

# Custom analysis focus
ddlog analyze --query "panic" --prompt "Focus on memory leaks and resource exhaustion"

# JSON output for integration
ddlog analyze --query "status:error" --output json

# Verbose mode to see progress
ddlog analyze -v --query "database timeout" --code-path ./app

# Using AWS Bedrock (no ANTHROPIC_API_KEY needed)
export USE_BEDROCK=true
aws sso login --profile my-profile
ddlog analyze --query "status:error" --from 2h
```

### Error Message Correlation with AST

```bash
# Find where an error message is generated
ddlog correlate --error "database connection failed" --code-path ./backend

# Deep analysis with AST and call graphs
ddlog correlate --error "timeout" --code-path ./app --ast --depth 3

# JSON output for programmatic use
ddlog correlate --error "nil pointer" --code-path . --output json

# Search with verbose output
ddlog correlate -v --error "authentication failed" --code-path ./src
```

### Service Dependency Mapping

```bash
# Map dependencies for a specific service
ddlog deps --service api-gateway --from 1h

# Query logs and map all service dependencies
ddlog deps --query "status:error" --from 2h

# Include code analysis for static dependencies
ddlog deps --service api --code-path ./backend --include-code

# Generate visual graph in DOT format
ddlog deps --service api --format dot > deps.dot
dot -Tpng deps.dot -o deps.png

# Generate Mermaid diagram for documentation
ddlog deps --service api --format mermaid > diagram.md

# JSON output for integration
ddlog deps --query "service:*" --format json

# Verbose output with detailed analysis
ddlog deps -v --service api --depth 3
```

### Remote Repository Analysis

```bash
# Analyze logs with remote repository
ddlog analyze --query "status:error" --repo https://github.com/user/repo

# Clone private repository with token (set GITHUB_TOKEN env var)
export GITHUB_TOKEN="your_token"
ddlog analyze --query "panic" --repo https://github.com/private/repo --mode agent

# Trace command with remote repo
ddlog trace --query "stack trace" --repo https://gitlab.com/user/project
```

### Cache Management

```bash
# Show cache statistics
ddlog cache stats

# List cached repositories
ddlog cache list

# Remove repositories older than 7 days
ddlog cache prune --older-than 7d

# Dry run to see what would be removed
ddlog cache prune --older-than 30d --dry-run

# Clear all cache
ddlog cache clear
```

### Command Options

```
Global Flags:
  -v, --verbose       Enable verbose output
  --no-cache          Disable caching

Search Command:
  -q, --query string    Search query string
  --from string         Start time (duration like '1h' or RFC3339 timestamp)
  --to string           End time (RFC3339 timestamp, defaults to now)
  --service string      Filter by service name
  --status string       Filter by status (info, warning, error, etc.)
  -l, --limit int       Maximum number of results (default 100)
  -o, --output string   Output format (table, json) (default "table")

Trace Command:
  --log-id string       Specific log ID to analyze
  -q, --query string    Query to find logs with stack traces
  --code-path string    Path to codebase for correlation (required)
  -o, --output string   Output format (table, json) (default "table")

Analyze Command:
  -q, --query string      Query to find logs to analyze (required)
  --from string           Time range for logs (default "1h")
  --code-path string      Path to codebase for correlation (optional)
  --repo string           Git repository URL to clone and analyze
  --prompt string         Custom analysis prompt for Claude
  --mode string           Analysis mode: direct, agent (default "direct")
  -o, --output string     Output format (text, json) (default "text")
  --max-tokens int        Maximum tokens for Claude response (default 4096)

Correlate Command:
  --error string          Error message to search for (required)
  --code-path string      Path to codebase (default ".")
  --ast                   Enable AST-based analysis
  --depth int             AST analysis depth for call graphs (default 2)
  -o, --output string     Output format (table, json) (default "table")

Deps Command:
  --service string        Specific service to analyze
  -q, --query string      Query to find logs
  --from string           Time range for logs (default "1h")
  --code-path string      Path to codebase for code analysis
  --include-code          Include static code analysis
  --depth int             Maximum dependency depth (default 3)
  --format string         Graph format (text, json, dot, mermaid) (default "text")
  -o, --output string     Output format (text, json) (default "text")

Cache Command:
  Subcommands:
    stats                 Show cache statistics
    list                  List cached repositories
    prune                 Prune old cache entries
      --older-than string Remove entries older than duration (e.g., 7d)
      --max-size int      Remove if total exceeds size (bytes)
      --dry-run           Preview what would be removed
    clear                 Clear all cache
```

## Usage Examples

This section provides comprehensive examples organized from basic to advanced use cases.

### Basic Log Search

```bash
# Search for errors in the last hour
ddlog search --query "status:error" --from 1h

# Search for specific service
ddlog search --service api --status error --limit 50

# Search with custom time range
ddlog search --query "failed" --from "2024-01-01T00:00:00Z" --to "2024-01-01T23:59:59Z"

# Output as JSON
ddlog search --query "status:error" --output json

# Disable caching for a specific query
ddlog search --query "status:error" --no-cache

# Verbose mode to see query details
ddlog search -v --service api --from 2h
```

### Stack Trace Analysis

```bash
# Analyze a specific log with stack trace
ddlog trace --log-id abc123 --code-path ./myapp

# Find and analyze logs with stack traces
ddlog trace --query "service:api status:error" --code-path ./backend

# Output correlation results as JSON
ddlog trace --query "status:error" --code-path ./app --output json

# Analyze with verbose output
ddlog trace -v --query "panic" --code-path ./src
```

### Error Message Correlation

```bash
# Find where an error message is generated
ddlog correlate --error "database connection failed" --code-path ./backend

# Deep analysis with AST and call graphs
ddlog correlate --error "timeout" --code-path ./app --ast --depth 3

# JSON output for programmatic use
ddlog correlate --error "nil pointer" --code-path . --output json

# Search with verbose output
ddlog correlate -v --error "authentication failed" --code-path ./src
```

### AI Analysis - Basic

```bash
# Basic AI analysis of recent errors
ddlog analyze --query "service:api status:error" --from 1h

# Analyze with code correlation for better context
ddlog analyze --query "status:error" --code-path ./backend --from 2h

# Custom analysis focus
ddlog analyze --query "panic" --prompt "Focus on memory leaks and resource exhaustion"

# JSON output for integration
ddlog analyze --query "status:error" --output json

# Verbose mode to see progress
ddlog analyze -v --query "database timeout" --code-path ./app
```

### AI Analysis - Agent Mode

```bash
# Agent mode for autonomous multi-step analysis
ddlog analyze --query "status:error" --mode agent --code-path ./backend

# Agent mode with custom prompt
ddlog analyze --query "timeout" --mode agent --prompt "Focus on database issues" --code-path ./app

# Agent mode with JSON output
ddlog analyze --query "panic" --mode agent --code-path ./src --output json
```

### AI Analysis - Deep Mode (Phase 7)

```bash
# Deep analysis mode - comprehensive investigation
ddlog analyze --query "status:error" --mode agent --deep --code-path ./backend

# Deep mode with custom max steps
ddlog analyze --query "timeout" --mode agent --deep --max-steps 30 --code-path ./app

# Deep mode with verbose output (shows all agent steps and cost)
ddlog analyze -v --query "error" --mode agent --deep --code-path ./app

# Deep mode with specific model
ddlog analyze --query "status:error" --mode agent --deep --code-path ./backend \
  --model anthropic.claude-3-haiku-20240307-v1:0
```

### Service Dependency Mapping

```bash
# Map dependencies for a specific service
ddlog deps --service api-gateway --from 1h

# Query logs and map all service dependencies
ddlog deps --query "status:error" --from 2h

# Include code analysis for static dependencies
ddlog deps --service api --code-path ./backend --include-code

# Generate visual graph in DOT format
ddlog deps --service api --format dot > deps.dot
dot -Tpng deps.dot -o deps.png

# Generate Mermaid diagram for documentation
ddlog deps --service api --format mermaid > diagram.md

# JSON output for integration
ddlog deps --query "service:*" --format json

# Verbose output with detailed analysis
ddlog deps -v --service api --depth 3
```

### Remote Repository Analysis

```bash
# Analyze logs with remote repository
ddlog analyze --query "status:error" --repo https://github.com/user/repo

# Clone private repository with token (set GITHUB_TOKEN env var)
export GITHUB_TOKEN="your_token"
ddlog analyze --query "panic" --repo https://github.com/private/repo --mode agent

# Trace command with remote repo
ddlog trace --query "stack trace" --repo https://gitlab.com/user/project

# Deep mode with remote repository
ddlog analyze --query "error" --repo https://github.com/user/repo --mode agent --deep
```

### AWS Bedrock Examples

```bash
# Using AWS Bedrock (no ANTHROPIC_API_KEY needed)
export USE_BEDROCK=true
aws sso login --profile my-profile
ddlog analyze --query "status:error" --from 2h

# Using specific Claude model with Bedrock
ddlog analyze --query "error" --mode agent --code-path ./app \
  --model us.anthropic.claude-sonnet-4-5-20250929-v1:0

# Using Claude Haiku for faster, cheaper analysis
ddlog analyze --query "warning" --model anthropic.claude-3-haiku-20240307-v1:0
```

### Cache Management

```bash
# Show cache statistics
ddlog cache stats

# List cached repositories
ddlog cache list

# Remove repositories older than 7 days
ddlog cache prune --older-than 7d

# Dry run to see what would be removed
ddlog cache prune --older-than 30d --dry-run

# Clear all cache
ddlog cache clear

# Disable cache for a single query
ddlog search --query "status:error" --no-cache
```

### Complete Example Outputs

#### Error Correlation Output

```bash
$ ddlog correlate --error "failed to load configuration" --code-path ./cmd/ddlog --ast

🔍 Error Message Correlation
Found 1 locations where this error is generated
================================================================================

📍 Matches

       FILE:LINE       | CONFIDENCE |                          CONTEXT
-----------------------+------------+-------------------------------------------------------------
  cmd/ddlog/root.go:57 | 100%       | return fmt.Errorf("failed to load configuration: %w", err)

📄 Detailed Analysis

1. cmd/ddlog/root.go:57 (100% confidence)

   Code Context:
    55 | 	cfg, err = config.Load()
    56 | 	if err != nil {
→   57 | 		return fmt.Errorf("failed to load configuration: %w", err)
    58 | 	}
    59 |

  ✓ Function Analysis:
    Function: initializeClients
    Lines: 52-91
    Returns: error
    Calls: Load, Errorf, Validate, NewClient, Errorf
           ... and 7 more
```

#### AI Analysis Output

```bash
$ ddlog analyze --query "service:api status:error" --code-path ./backend

🤖 AI Analysis Report
Model: claude-sonnet-4-5-20250929-v1:0
Analyzed: 2024-12-12 20:45:32
================================================================================

📋 Summary
Database connection pool exhaustion causing cascading failures in the API service

Severity: HIGH

🔍 Root Cause Analysis

The issue stems from improper connection pool management in the database layer.
The application is not releasing connections back to the pool after use, leading
to exhaustion under moderate load.

Confidence: 85%
Category: bug

📊 Evidence:
  1. [log] Multiple "connection pool timeout" errors in logs
     Source: api-service:234
  2. [stack_trace] Goroutine leak in database/connection.go
  3. [code] Missing defer db.Close() in query handlers

💡 Recommendations

1. Fix Connection Leak [HIGH]
   Add proper cleanup in database query handlers

   Steps:
   1. Add defer statements to close connections
   2. Implement connection timeout
   3. Add monitoring for pool usage

   Suggested Code Changes:

   📝 backend/database/query.go:45
   Fix missing connection cleanup

   Before:
   ```
   conn := db.GetConnection()
   result := conn.Query(sql)
   return result
   ```

   After:
   ```
   conn := db.GetConnection()
   defer conn.Close()
   result := conn.Query(sql)
   return result
   ```

   Why: Ensures connections are always returned to pool

2. Increase Pool Size [MEDIUM]
   Temporarily increase max_connections while fixing leaks
```

#### Deep Mode Analysis Output

```bash
$ ddlog analyze --query "status:error" --mode agent --deep --code-path ./backend

🤖 AI Agent Analysis Report
Total Steps: 18
Duration: 2m 15s
================================================================================

🔄 Analysis Steps

→ Step 1: Initial Analysis
  Action: initial_analysis
  Time: 14:32:15
  📥 Input:
    logs_count: 10
    has_correlation: true

→ Step 2: Service Discovery
  Action: discover_services
  Time: 14:32:22
  📤 Output:
    http_clients: 5
    grpc_clients: 2
    services: [api-gateway, user-service, payment-service]

→ Step 3: Query APM Traces
  Action: query_apm_traces
  Time: 14:32:28
  📤 Output:
    trace_count: 45
    error_traces: 12

→ Step 4: Query Metrics
  Action: query_metrics
  Time: 14:32:35
  📤 Output:
    error_rate: 15.2%
    avg_latency: 1250ms

... (18 steps total)

📊 Final Analysis
================================================================================

Root Cause: Database connection pool exhaustion (Confidence: 95%)

Evidence:
- Metrics: Connection pool at 100% after v2.1.3 deploy
- Git: commit abc123 changed pool size 50→10
- APM: 200ms+ latency spike post-deployment
- Logs: Errors across 3 downstream services

================================================================================
💰 Cost Summary
--------------------------------------------------------------------------------

🤖 Claude API:
  Input Tokens:  125,450
  Output Tokens: 18,230
  Total Requests: 18
  Estimated Cost: $0.65

📊 Datadog API Calls:
  Logs API v2:   8 calls
  APM Traces:    3 calls
  Metrics API:   5 calls
  Total API Calls: 16

🔄 Agent Operations:
  Total Steps: 18 (max depth: 20)
  Actions Breakdown:
    - search_code: 2
    - query_apm_traces: 3
    - query_metrics: 5
    - analyze_git_history: 3
    - discover_services: 1
    - find_deployments: 1
    - widen_log_search: 2
    - read_full_file: 1

================================================================================
```

#### Dependency Mapping Output

```bash
$ ddlog deps --service api --from 1h

🔗 Service Dependency Map
Analyzed: 2024-12-12 21:30:00
Services: 4 | Dependencies: 5
================================================================================

📦 Services

SERVICE     | TYPE     | ENDPOINTS | OUTBOUND CALLS
------------+----------+-----------+----------------
api         | service  | 12        | 25
database    | database | 8         | 0
redis       | redis    | 5         | 0
kafka       | kafka    | 3         | 0

🔀 Dependencies

FROM → TO         | PROTOCOL | CALLS | ERRORS | AVG LATENCY
------------------+----------+-------+--------+-------------
api → database    | sql      | 150   | 3      | 45ms
api → redis       | redis    | 80    | 0      | 5ms
api → kafka       | kafka    | 20    | 1      | 120ms

📊 Service Details

• api [service]
  Endpoints: 12
  → Calls: database, redis, kafka

• database [database]
  Endpoints: 8
  ← Called by: api

💡 Visualization
To generate a visual graph:
  ddlog deps --service api --format dot | dot -Tpng -o deps.png
  ddlog deps --service api --format mermaid > diagram.md
```

#### Cache Statistics Output

```bash
$ ddlog cache stats

📊 Cache Statistics
================================================================================

📁 Location
  /Users/user/.cache/ddlog

💾 Size
  Total: 45.2 MB
  Files: 1,234
  Directories: 15

🔗 Cached Repositories
  Count: 3
  Total Size: 42.8 MB
  Oldest: github.com/user/repo (2 days ago)
  Newest: gitlab.com/user/project (1h ago)
```

### Output Format Examples

```bash
# Table output (default)
ddlog search --query "status:error"

# JSON output for programmatic use
ddlog search --query "status:error" --output json

# Process JSON with jq
ddlog search --query "status:error" --output json | jq '.logs[] | {service, message}'

# JSON output for AI analysis
ddlog analyze --query "status:error" --output json > analysis.json

# DOT format for dependency graphs
ddlog deps --service api --format dot > deps.dot

# Mermaid format for documentation
ddlog deps --service api --format mermaid > diagram.md
```

## AI Provider Support

ddlog supports multiple AI providers for Claude access:

### 1. Anthropic API (Direct)
- Best for: Individual developers, direct API access
- Setup: `export ANTHROPIC_API_KEY="your-key"`
- Pros: Simple setup, no AWS account needed
- Cons: Requires API key management

### 2. AWS Bedrock (Enterprise)
- Best for: Enterprise users, SSO authentication, AWS-integrated environments
- Setup: `aws configure sso` + `export USE_BEDROCK=true`
- Pros: SSO integration, no API key to manage, centralized billing
- Cons: Requires AWS account and permissions

The tool automatically selects the provider based on:
1. If `USE_BEDROCK=true`: Use Bedrock
2. If `ANTHROPIC_API_KEY` is set: Use Anthropic API
3. If AWS credentials exist and no Anthropic key: Use Bedrock
4. Otherwise: Error with helpful message

### Model Selection

You can specify which Claude model to use with the `--model` flag:

```bash
# Use default (Claude Sonnet 4.5)
ddlog analyze --query "status:error" --from 6h

# Use Claude Haiku (faster, cheaper)
ddlog analyze --query "status:error" --from 6h \
  --model anthropic.claude-3-haiku-20240307-v1:0

# Use Claude 3.5 Sonnet (previous generation)
ddlog analyze --query "status:error" --from 6h \
  --model anthropic.claude-3-5-sonnet-20240620-v1:0
```

**Available Bedrock Models:**
- `us.anthropic.claude-sonnet-4-5-20250929-v1:0` - Latest, most capable (default)
- `anthropic.claude-3-5-sonnet-20240620-v1:0` - Previous generation
- `anthropic.claude-3-sonnet-20240229-v1:0` - Good balance
- `anthropic.claude-3-haiku-20240307-v1:0` - Fast and cost-effective
- `anthropic.claude-v2:1` - Legacy

**Check available models in your region:**
```bash
aws bedrock list-foundation-models --region us-east-1 \
  --query "modelSummaries[?contains(modelId, 'claude')].modelId" \
  --output table
```

## Architecture

```
ddlog/
├── cmd/ddlog/              # CLI commands (Cobra)
├── internal/               # Private packages
│   ├── ai/                 # AI providers (Anthropic, Bedrock) & agent
│   ├── datadog/            # Datadog API v2 client
│   ├── cache/              # Disk-based cache with TTL
│   ├── analyzer/           # Code analysis with AST
│   ├── correlator/         # Log-to-code correlation
│   ├── tracer/             # Service dependency mapping
│   └── git/                # Git clone operations
└── pkg/                    # Public packages
    ├── config/             # Configuration management
    └── models/             # Shared data models
```

## Development

### Building

```bash
make build          # Build the binary
make test           # Run tests
make lint           # Run linter
make clean          # Clean build artifacts and cache
```

### Project Structure

- **cmd/ddlog/**: Command-line interface implementation
- **internal/**: Private application code
  - **datadog/**: Datadog API client wrapper
  - **cache/**: File-based caching with TTL management
  - **config/**: Configuration loading and validation
- **pkg/**: Public reusable packages
  - **models/**: Shared data structures
- **test/**: Test files
  - **integration/**: Integration tests

### Testing

The project includes comprehensive integration tests that verify end-to-end functionality without requiring live API access.

#### Running Tests

```bash
# Run all tests
go test -v ./...

# Run integration tests only
go test -v ./test/integration/...

# Run specific test suite
go test -v ./test/integration/ -run TestSearchCommand

# Run with timeout
go test -v ./test/integration/... -timeout 30s
```

#### Test Structure

**Mock Servers** (`test/integration/testutil/mock_server.go`):
- `MockDatadogServer()` - Simulates Datadog Logs API v2
- `MockAnthropicServer()` - Simulates Claude API with structured responses

**Test Suites**:
- `search_test.go` - Tests Datadog log search functionality
- `analyze_test.go` - Tests AI-powered analysis (direct and agent modes)
- `correlate_test.go` - Tests code correlation, AST analysis, and stack trace parsing
- `git_test.go` - Tests git repository operations and caching

**What's Tested**:
- Datadog API integration with mock responses
- Claude AI analysis with both Anthropic and Bedrock providers
- Multi-language stack trace parsing (Go, Python, Java, JavaScript)
- Code correlation and confidence scoring
- AST-based function analysis
- Call graph generation
- Error message search in codebase
- Git repository caching and cleanup

#### Writing Tests

Integration tests use mock servers to avoid external dependencies:

```go
func TestYourFeature(t *testing.T) {
    // Setup mock servers
    mockDD := testutil.MockDatadogServer()
    defer mockDD.Close()

    mockClaude := testutil.MockAnthropicServer()
    defer mockClaude.Close()

    // Create clients pointed at mocks
    ddClient, _ := datadog.NewClient("test-key", "test-app", "datadoghq.com")
    ddClient.SetHost(mockDD.URL)

    claudeClient, _ := ai.NewClient("test-key", "model")
    claudeClient.SetBaseURL(mockClaude.URL)

    // Run your test...
}
```

## Roadmap

### Phase 1: Foundation ✅ (Completed)
- [x] Configuration management with env vars
- [x] Datadog Logs API v2 integration
- [x] Local file caching with TTL
- [x] Search command with query builder
- [x] Table and JSON output formats

### Phase 2: Code Analysis ✅ (Completed)
- [x] Multi-language stack trace parser (Go, Python, Java, JS)
- [x] Code searcher with .gitignore support
- [x] Log-to-code correlation with confidence scoring
- [x] Trace command with context display

### Phase 3: Claude Integration ✅ (Completed)
- [x] Claude API client with Anthropic API v2
- [x] Intelligent prompt templates for different analysis types
- [x] Analyze command with direct mode
- [x] AI-powered root cause analysis
- [x] Fix recommendations with code examples
- [x] Evidence-based explanations
- [x] Severity and impact assessment

### Phase 4: Advanced Features ✅ (Completed)
- [x] AST analyzer for Go code
- [x] Claude agent mode with multi-step orchestration
- [x] Deep code correlation with confidence scoring
- [x] Correlate command with AST analysis
- [x] Call graph generation for function tracing

### Phase 5: Multi-Service Analysis ✅ (Completed)
- [x] Dependency tracer with log parsing
- [x] Dependency graph builder with multiple formats
- [x] Service dependency mapping
- [x] Graph visualization (DOT, Mermaid, JSON)
- [x] Code walker for static analysis
- [x] Service statistics and metrics

### Phase 6: Git Integration ✅ (Completed)
- [x] Git clone operations with go-git
- [x] Remote repository analysis support
- [x] Cache management commands (stats, list, prune, clear)
- [x] Smart repository caching
- [x] Authentication support (HTTPS, SSH)
- [x] Repository metadata tracking

## Cache Management

The tool automatically caches log queries and cloned repositories to improve performance. Cache files are stored in `~/.cache/ddlog/` by default. See the [Usage Examples](#usage-examples) section for cache management commands and output examples.

## Contributing

This is an early-stage project. Future contributions will be welcome once the core features are complete.

## License

TBD

## Support

For issues and feature requests, please contact the maintainer or refer to the project documentation.

# ddlog - Datadog Log Analysis CLI with Claude AI

A powerful Go CLI tool for intelligent Datadog log analysis with Claude AI integration.

## Features

- **Datadog Integration**: Search and analyze logs using the Datadog Logs API v2
- **Local Caching**: Fast query results with intelligent TTL-based caching
- **Flexible Querying**: Query builder with time ranges, service filters, and more
- **Multiple Output Formats**: Table and JSON output support
- **Color-Coded Results**: Easy-to-read color-coded log status
- **Multi-Language Stack Trace Parsing**: Supports Go, Python, Java, and JavaScript
- **Intelligent Code Matching**: Automatically finds source files from stack traces
- **Error Message Search**: Searches codebase for error messages from logs
- **Code Context Display**: Shows code snippets with surrounding context
- **Confidence Scoring**: Scores correlation matches for relevance
- **Root Cause Analysis**: AI-powered identification of issue causes
- **Log Aggregation**: Automatic pattern detection with counts and percentages
- **Fix Recommendations**: Specific, actionable suggestions with code examples
- **Evidence-Based Analysis**: Links findings to logs, stack traces, and code
- **Severity Assessment**: Automatic categorization of issue severity
- **Service Impact Analysis**: Understanding of downstream effects
- **AST-Based Code Analysis**: Deep Go code analysis with function inspection
- **Claude Agent Mode**: Autonomous multi-step analysis with code correlation
- **Call Graph Generation**: Understand function relationships and error propagation
- **Service Dependency Mapping**: Automatic detection of service-to-service calls
- **Log-Based Tracing**: Extract dependencies from HTTP, gRPC, Kafka, and database calls
- **Multiple Export Formats**: JSON, DOT (Graphviz), Mermaid, and human-readable text
- **Dependency Visualization**: Generate visual dependency graphs
- **Remote Repository Cloning**: Automatically clone and cache git repositories
- **Smart Caching**: Reuse cloned repositories to avoid redundant clones
- **Authentication Support**: HTTPS tokens and SSH key authentication
- **APM Integration**: Query APM traces and correlate with logs for request flow analysis
- **Metrics Analysis**: Check service health, error rates, and latency percentiles
- **Service Discovery**: Auto-discover microservice dependencies from codebase
- **Git History Correlation**: Analyze recent commits, blame lines, and deployment history
- **Cost Tracking**: Real-time tracking of Claude API costs and Datadog API usage

## Installation

### Download Binary

```bash
# Mac M1/M2/M3
curl -L [URL]/ddlog-darwin-arm64.tar.gz | tar xz
chmod +x ddlog-darwin-arm64 && mv ddlog-darwin-arm64 /usr/local/bin/ddlog

# Mac Intel
curl -L [URL]/ddlog-darwin-amd64.tar.gz | tar xz
chmod +x ddlog-darwin-amd64 && mv ddlog-darwin-amd64 /usr/local/bin/ddlog

# Linux
curl -L [URL]/ddlog-linux-amd64.tar.gz | tar xz
chmod +x ddlog-linux-amd64 && mv ddlog-linux-amd64 /usr/local/bin/ddlog
```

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

# Deep mode - comprehensive investigation with APM, metrics, git history
ddlog analyze --query "status:error" --mode agent --deep --code-path ./backend

# Deep mode with custom max steps
ddlog analyze --query "timeout" --mode agent --deep --max-steps 30 --code-path ./app

# Skip interactive chat prompt after analysis
ddlog analyze --query "status:error" --mode agent --no-interactive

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
  --deep                  Enable deep analysis (APM, metrics, git history)
  --max-steps int         Maximum agent steps (default: 5 normal, 20 deep)
  --no-interactive        Skip interactive chat prompt after analysis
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

## Example Outputs

### Error Correlation Output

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

### AI Analysis Output

```bash
$ ddlog analyze --query "service:api status:error" --code-path ./backend

🤖 AI Analysis Report
Model: claude-sonnet-4-5-20250929-v1:0
Analyzed: 2024-12-12 20:45:32
================================================================================

## Log Aggregation Summary
**Total Logs Analyzed:** 150

### By Status
- error: 120 (80.0%)
- warn: 30 (20.0%)

### Top Error Patterns
**Pattern 1:** 85 occurrences (56.7%)
- Services: api, worker
- Sample: `connection timeout to database`

📋 Summary
Database connection pool exhaustion causing cascading failures in the API service

Severity: HIGH

🔍 Root Cause Analysis

Based on 85 occurrences (56.7% of logs) of connection timeout errors across
api and worker services, the issue stems from improper connection pool management
in the database layer. The application is not releasing connections back to the
pool after use, leading to exhaustion under moderate load.

Confidence: 85%
Category: bug

📊 Evidence:
  1. [aggregation] 85 occurrences of connection timeout pattern (56.7% of total)
  2. [log] Multiple "connection pool timeout" errors in logs
     Source: api-service:234
  3. [stack_trace] Goroutine leak in database/connection.go
  4. [code] Missing defer db.Close() in query handlers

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
   conn := db.GetConnection()
   result := conn.Query(sql)
   return result

   After:
   conn := db.GetConnection()
   defer conn.Close()
   result := conn.Query(sql)
   return result

   Why: Ensures connections are always returned to pool

2. Increase Pool Size [MEDIUM]
   Temporarily increase max_connections while fixing leaks
```

### Deep Mode Analysis Output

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
Would you like to continue with interactive chat for follow-up questions? [y/N]:
```

### Dependency Mapping Output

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

### Cache Statistics Output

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

## Cache Management

The tool automatically caches log queries and cloned repositories to improve performance. Cache files are stored in `~/.cache/ddlog/` by default.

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

## Troubleshooting

### AWS Credentials Error
```
Error: no EC2 IMDS role found
```
**Fix**: Set AWS profile and login:
```bash
export AWS_PROFILE=your-profile-name
aws sso login
```

### Datadog API Error
```
Error: 403 Forbidden
```
**Fix**: Verify both `DD_API_KEY` and `DD_APP_KEY` are set correctly.

### No Logs Found
**Fix**: Check your query syntax and time range. Use `-v` for verbose output.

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

### Testing

```bash
# Run all tests
go test -v ./...

# Run integration tests only
go test -v ./test/integration/...

# Run specific test suite
go test -v ./test/integration/ -run TestSearchCommand
```

## License

Internal use only.

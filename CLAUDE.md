# ddlog - Claude Context Guide

## Project Overview

**ddlog** is a Go CLI tool for intelligent Datadog log analysis with Claude AI integration. It provides:
- Datadog Logs API v2 search with local caching
- AI-powered root cause analysis using Claude (via Anthropic API or AWS Bedrock)
- Stack trace parsing and code correlation (Go, Python, Java, JavaScript)
- AST-based code analysis for Go
- Service dependency mapping
- Git repository cloning for remote code analysis
- **Deep analysis mode:** Multi-dimensional investigation across APM, metrics, git history, and service discovery
- **Cost tracking:** Real-time tracking of Claude API costs and Datadog API usage

**Tech Stack:** Go 1.24+, Cobra CLI, Datadog API v2, Anthropic/Bedrock, go-git

## Architecture

```
ddlog/
├── cmd/ddlog/              # CLI commands (Cobra framework)
│   ├── root.go            # Root command setup
│   ├── search.go          # Log search command
│   ├── analyze.go         # AI analysis command
│   ├── trace.go           # Stack trace analysis
│   ├── correlate.go       # Error correlation
│   ├── deps.go            # Dependency mapping
│   └── cache.go           # Cache management
├── internal/              # Private packages
│   ├── ai/               # Claude API clients
│   │   ├── client.go     # Anthropic API client
│   │   ├── bedrock.go    # AWS Bedrock client
│   │   ├── provider.go   # Provider abstraction (with TrackedProvider)
│   │   ├── agent.go      # Multi-step agent mode (extended with deep mode)
│   │   └── prompts.go    # AI prompt templates
│   ├── datadog/          # Datadog API wrapper
│   │   ├── client.go     # API client
│   │   ├── query.go      # Query builder
│   │   ├── types.go      # Request/response types
│   │   ├── apm.go        # APM trace querying (Phase 7)
│   │   ├── metrics.go    # Metrics API client (Phase 7)
│   │   └── service_map.go # Service dependency mapping (Phase 7)
│   ├── cache/            # File-based caching
│   │   └── disk.go       # Disk cache with TTL
│   ├── analyzer/         # Code analysis
│   │   ├── stacktrace.go # Multi-language parser
│   │   ├── search.go     # Code search
│   │   └── ast.go        # AST analysis for Go
│   ├── correlator/       # Log-to-code correlation
│   ├── tracer/           # Service dependency mapping
│   ├── cost/             # Cost tracking (Phase 7)
│   │   └── tracker.go    # Claude & Datadog cost tracking
│   ├── discovery/        # Service discovery (Phase 7)
│   │   └── service_discovery.go # Auto-discover dependencies from code
│   └── git/              # Git operations
│       ├── client.go     # Repository cloning
│       ├── types.go      # Git types
│       └── history.go    # History analysis, blame, deployments (Phase 7)
├── pkg/                   # Public packages
│   ├── config/           # Configuration
│   │   ├── config.go     # Config loading
│   │   ├── env.go        # Environment variables
│   │   └── types.go      # Config structs
│   └── models/           # Shared data structures
├── test/integration/     # Integration tests
│   ├── testutil/         # Mock servers
│   ├── search_test.go    # Search tests
│   ├── analyze_test.go   # Analysis tests
│   ├── correlate_test.go # Correlation tests
│   └── git_test.go       # Git tests
└── Makefile              # Build commands
```

## Key Design Patterns

### 1. Provider Pattern (AI Clients)
- **Interface:** `ai.Provider` abstracts Anthropic and Bedrock
- **Selection Logic:** Automatic based on env vars (USE_BEDROCK, ANTHROPIC_API_KEY, AWS credentials)
- **Usage:** All AI operations use `Provider` interface for flexibility

### 2. Query Builder Pattern (Datadog)
```go
qb := datadog.NewQueryBuilder().
    WithQuery("status:error").
    WithService("api").
    WithTimeRange(from, to).
    WithLimit(100)
req := qb.BuildRequest()
```

### 3. TrackedProvider Pattern (Phase 7)
- **Wrapper:** `TrackedProvider` wraps any `Provider` to automatically track costs
- **Transparent:** No code changes needed in analysis logic
- **Usage:**
```go
baseProvider, _ := ai.NewProvider(ctx, config)
trackedProvider := &ai.TrackedProvider{
    Provider: baseProvider,
    Tracker:  costTracker,
}
// All calls through trackedProvider are automatically tracked
```

### 4. Deep Agent Mode Actions
Eight new autonomous actions for comprehensive investigation:
- `query_apm_traces`: Query APM for request flows and spans
- `query_metrics`: Query performance metrics and error rates
- `check_service_health`: Get current service health metrics
- `analyze_git_history`: Get recent commits to specific files
- `discover_services`: Auto-discover dependencies from codebase
- `find_deployments`: Find recent deployments from git tags
- `correlate_traces`: Correlate APM traces with logs
- `widen_log_search`: Search broader time ranges (up to 24h)

### 5. Cache Key Generation
- Cache keys use SHA256 hash of query parameters
- Timestamps rounded to nearest minute for better hit rate
- Format: `SHA256(query|from_rounded|to_rounded|limit)`

### 6. Cost Tracking (Phase 7)
**Claude API Pricing (per million tokens):**
```go
Claude Sonnet 4.5:    Input: $3.00   Output: $15.00
Claude 3.5 Sonnet:    Input: $3.00   Output: $15.00
Claude Haiku:         Input: $0.25   Output: $1.25
Claude Opus:          Input: $15.00  Output: $75.00
```

**Tracked Metrics:**
- Claude: Total input/output tokens, requests, estimated cost per model
- Datadog: API call counts (logs v2, APM traces, metrics)
- Agent: Total steps, action type breakdown, max depth reached

### 7. Time Handling
- **Input:** User provides relative times (`1h`, `30m`) in local timezone
- **Processing:** `time.Now()` gets local time, subtract duration
- **API Calls:** Convert to UTC with `.UTC()` and format as RFC3339
- **Critical:** Always use `.UTC().Format(time.RFC3339)` for Datadog API

## Environment Variables

### Required
```bash
DD_API_KEY=your-datadog-api-key
DD_APP_KEY=your-datadog-app-key
```

### AI Provider (choose one)
```bash
# Option 1: Direct Anthropic API
ANTHROPIC_API_KEY=your-key

# Option 2: AWS Bedrock
USE_BEDROCK=true
AWS_PROFILE=your-sso-profile
AWS_REGION=us-east-1  # optional, defaults to us-east-1
```

### Optional
```bash
DD_SITE=datadoghq.com           # Datadog site
ANTHROPIC_MODEL=model-id         # Override default model
DDLOG_CACHE_DIR=~/.cache/ddlog  # Cache directory
```

## Critical Implementation Details

### 1. Datadog API Configuration
- **Host format:** `api.datadoghq.com` (NO https:// prefix - SDK adds it)
- **Authentication:** Both API key and App key required in context
- **Time format:** Must use `.UTC().Format(time.RFC3339)` for from/to timestamps
- **Bug fixed:** Line 31 in `client.go` - removed `https://` prefix

### 2. Claude Model IDs

**Bedrock Models:**
```go
// Default (latest)
"us.anthropic.claude-sonnet-4-5-20250929-v1:0"

// Alternatives
"anthropic.claude-3-5-sonnet-20240620-v1:0"  // Previous gen
"anthropic.claude-3-sonnet-20240229-v1:0"    // Good balance
"anthropic.claude-3-haiku-20240307-v1:0"     // Fast/cheap
"anthropic.claude-v2:1"                      // Legacy
```

**Direct Anthropic API:**
```go
"claude-sonnet-4-5-20250929-v1:0"
```

### 3. Test Mock Servers
- `MockDatadogServer()`: Returns realistic log data with stack traces
- `MockAnthropicServer()`: Returns structured analysis responses
- Use `SetHost()` and `SetBaseURL()` to point clients at mocks

## Common Commands

### Build & Test
```bash
make build                    # Build binary to bin/ddlog
make test                     # Run all tests
go test -v ./test/integration/...  # Integration tests only
make clean                    # Clean build artifacts and cache
```

### Search Logs
```bash
./bin/ddlog search --query "service:api status:error" --from 1h --limit 10 -v
./bin/ddlog search --service api --from 6h --output json
./bin/ddlog cache stats
```

### AI Analysis
```bash
# Basic analysis
./bin/ddlog analyze --query "service:api status:error" --from 2h

# With code correlation
./bin/ddlog analyze --query "status:error" --code-path ./myapp --from 6h

# Agent mode (multi-step)
./bin/ddlog analyze --query "status:error" --mode agent --code-path ./myapp

# Deep analysis mode (Phase 7) - comprehensive investigation
./bin/ddlog analyze --query "status:error" --mode agent --deep --code-path ./backend

# Deep mode with custom max steps
./bin/ddlog analyze --query "timeout" --mode agent --deep --max-steps 30 --code-path ./app

# Deep mode with verbose output (shows cost tracking)
./bin/ddlog analyze -v --query "timeout" --mode agent --deep --code-path ./app

# Custom model
./bin/ddlog analyze --query "status:error" --model anthropic.claude-3-haiku-20240307-v1:0
```

### Other Commands
```bash
# Stack trace analysis
./bin/ddlog trace --query "panic" --code-path ./app

# Error correlation
./bin/ddlog correlate --error "database connection failed" --code-path . --ast

# Service dependencies
./bin/ddlog deps --service api-gateway --from 1h --format dot
```

## Known Issues & Solutions

### Issue 1: Timezone Handling
**Problem:** Relative times (`1h`, `2h`) weren't working correctly
**Root Cause:** Time format didn't properly convert to UTC
**Fix:** Use `.UTC().Format(time.RFC3339)` in `client.go:75-76`
**Status:** ✅ Fixed

### Issue 2: Cache Not Working
**Problem:** Same query didn't hit cache
**Root Cause:** Cache key included exact timestamp (changes every second)
**Fix:** Round timestamps to nearest minute in `generateCacheKey()`
**Status:** ✅ Fixed

### Issue 3: Invalid Bedrock Model
**Problem:** Model ID `us.anthropic.claude-sonnet-4-5-v2:0` was invalid
**Root Cause:** Incorrect model ID format
**Fix:** Updated to `us.anthropic.claude-sonnet-4-5-20250929-v1:0`
**Status:** ✅ Fixed

### Issue 4: Double HTTPS Prefix
**Problem:** URL error: `parse "https://https:%2F%2Fapi.datadoghq.com..."`
**Root Cause:** Datadog SDK adds `https://` automatically
**Fix:** Changed `configuration.Host` to `api.datadoghq.com` (no https://)
**Status:** ✅ Fixed

### Issue 5: Deep Mode Requires Datadog Credentials
**Problem:** Deep mode APM/metrics queries fail without proper Datadog setup
**Root Cause:** Deep mode requires DD_API_KEY and DD_APP_KEY for APM/metrics APIs
**Fix:** Ensure both keys are set, gracefully skip unavailable features
**Status:** ✅ Handled - Features degrade gracefully

### Issue 6: Cost Tracking in Non-Deep Mode
**Problem:** Cost tracking only available in deep mode
**Root Cause:** TrackedProvider only used when --deep flag is set
**Solution:** Cost tracking is intentional for deep mode only (extensive API usage)
**Status:** ✅ By Design

## Development Workflow

### Adding a New Command
1. Create `cmd/ddlog/yourcommand.go`
2. Define command struct with Cobra
3. Add flags in `init()` function
4. Register with `rootCmd.AddCommand(yourCmd)` in `init()`
5. Implement `RunE` function
6. Update README with examples

### Adding a New AI Feature
1. Add to `internal/ai/` package
2. Use `Provider` interface for AI calls
3. Add prompt template to `prompts.go`
4. Update `agent.go` if adding agent capability
5. Add tests to `test/integration/analyze_test.go`

### Adding a Deep Mode Action
1. Define action constant in `internal/ai/agent.go`
2. Add action handler in `ExecuteStep()` switch statement
3. Update `buildAgentSystemPrompt()` to document new action
4. Add cost tracking: `a.costTracker.TrackAgentStep(actionType)`
5. Test with `--deep --max-steps N` flags
6. Document action parameters and output format

### Modifying Time Handling
- **Always** use `time.Now()` for current time (uses local timezone)
- **Always** convert to UTC before API calls: `.UTC()`
- **Always** format as RFC3339: `.Format(time.RFC3339)`
- **Never** use custom time formats with timezone hardcoded

## Testing Strategy

### Integration Tests
- Use mock servers (no real API calls)
- Test files in `test/integration/`
- Run with: `go test -v ./test/integration/...`

### Mock Servers
```go
mockDD := testutil.MockDatadogServer()
defer mockDD.Close()

ddClient, _ := datadog.NewClient("key", "app", "datadoghq.com")
ddClient.SetHost(mockDD.URL)  // Point at mock
```

### Test Coverage
- ✅ Datadog search operations
- ✅ Claude AI analysis (both providers)
- ✅ Multi-language stack trace parsing
- ✅ Code correlation with confidence scoring
- ✅ AST analysis and call graphs
- ✅ Git operations and caching

## Debugging Tips

### Enable Verbose Output
```bash
./bin/ddlog search --query "..." --from 1h -v
```
Shows:
- Query being executed
- Time range (both local and UTC)
- Cache key
- Cache hit/miss
- Custom model (if using --model)

### Check Cache
```bash
./bin/ddlog cache stats    # View cache statistics
./bin/ddlog cache clear    # Clear all cache
ls -la ~/.cache/ddlog/     # Inspect cache files
```

### Verify API Credentials
```bash
echo $DD_API_KEY
echo $DD_APP_KEY
echo $USE_BEDROCK
echo $AWS_PROFILE
```

### Check Bedrock Models
```bash
aws bedrock list-foundation-models --region us-east-1 \
  --query "modelSummaries[?contains(modelId, 'claude')].modelId" \
  --output table
```

### Test Datadog Query
Try in Datadog UI first, then copy exact query:
```bash
./bin/ddlog search --query "YOUR_EXACT_UI_QUERY" --from 6h -v
```

### Deep Mode Debugging
```bash
# Run with verbose to see all agent steps
./bin/ddlog analyze --query "error" --mode agent --deep -v --code-path ./app

# Check cost breakdown
# Cost summary automatically displayed at end of deep mode analysis

# Test specific deep actions by limiting steps
./bin/ddlog analyze --query "error" --mode agent --deep --max-steps 3 --code-path ./app

# Verify service discovery
# Check stderr output for "Discovered N HTTP clients, M gRPC services"
```

**Common Deep Mode Issues:**
- APM queries returning empty: Ensure service names match Datadog exactly
- Git history not working: Verify code-path is a valid git repository
- Service discovery finds nothing: Check if codebase uses supported patterns
- High costs: Use `--max-steps` to limit investigation depth

## Important Code Locations

### Configuration
- `pkg/config/types.go:50-65` - Default values and model selection
- `pkg/config/env.go:14-36` - Environment variable loading

### Time Handling
- `internal/datadog/query.go:134-144` - ParseTimeRange (relative times)
- `internal/datadog/client.go:75-76` - UTC conversion for API
- `cmd/ddlog/search.go:230-240` - Cache key with rounded timestamps

### AI Provider
- `internal/ai/provider.go:31-68` - Provider selection logic
- `internal/ai/provider.go:TrackedProvider` - Cost tracking wrapper (Phase 7)
- `internal/ai/bedrock.go:28-54` - AWS Bedrock client
- `internal/ai/client.go:27-48` - Anthropic API client

### Deep Mode (Phase 7)
- `internal/cost/tracker.go` - Cost tracking for Claude & Datadog
- `internal/datadog/apm.go` - APM trace querying
- `internal/datadog/metrics.go` - Metrics API client
- `internal/datadog/service_map.go` - Service dependency mapping
- `internal/discovery/service_discovery.go` - Auto-discover services from code
- `internal/git/history.go` - Git history, blame, deployments
- `internal/ai/agent.go:ExecuteStep` - 8 deep mode action handlers
- `cmd/ddlog/analyze.go:114-116` - --deep and --max-steps flags

### Testing
- `test/integration/testutil/mock_server.go` - Mock server implementations
- `test/integration/search_test.go:39-44` - Example of using mocks

## Quick Reference

### File Naming Conventions
- Commands: `cmd/ddlog/<command>.go`
- Internal packages: `internal/<package>/<feature>.go`
- Types: `*_types.go` or just `types.go`
- Tests: `*_test.go`

### Import Paths
```go
"github.com/yourusername/ddlog/internal/ai"
"github.com/yourusername/ddlog/internal/datadog"
"github.com/yourusername/ddlog/pkg/config"
"github.com/yourusername/ddlog/pkg/models"
```

### Common Patterns
```go
// Verbose output
if verboseFlag {
    fmt.Fprintf(os.Stderr, "Debug info\n")
}

// Error handling
if err != nil {
    return fmt.Errorf("operation failed: %w", err)
}

// Time to UTC for API
timestamp.UTC().Format(time.RFC3339)

// Provider usage
provider, err := ai.NewProvider(ctx, ai.ProviderConfig{
    Model:      modelID,
    UseBedrock: true,
    // ...
})
```

## Resources

- **Datadog API Docs:** https://docs.datadoghq.com/api/latest/logs/
- **Anthropic API Docs:** https://docs.anthropic.com/claude/reference
- **AWS Bedrock Docs:** https://docs.aws.amazon.com/bedrock/
- **Cobra CLI:** https://github.com/spf13/cobra
- **Go Time Package:** https://pkg.go.dev/time

## Version History

- **Phase 7 (Current):** Deep analysis mode - APM, metrics, git history, service discovery, cost tracking
- **Phase 6:** All features complete, AWS Bedrock support, model selection, interactive TUI
- **Phase 5:** Multi-service dependency mapping
- **Phase 4:** AST analysis and agent mode
- **Phase 3:** Claude AI integration
- **Phase 2:** Code correlation and stack traces
- **Phase 1:** Basic search and caching

## Phase 7 Deep Analysis Features

### What's New
- **APM Integration:** Query traces, analyze spans, correlate with logs
- **Metrics Analysis:** Error rates, latency percentiles (p50/p95/p99), service health
- **Git History:** Recent commits, git blame, deployment correlation via tags
- **Service Discovery:** Auto-discover HTTP/gRPC/DB/MQ dependencies from code (9+ languages)
- **Cost Tracking:** Real-time Claude API costs and Datadog call counts
- **Extended Agent:** 20-step autonomous investigation (vs 5 in normal mode)
- **8 New Actions:** query_apm_traces, query_metrics, check_service_health, analyze_git_history, discover_services, find_deployments, correlate_traces, widen_log_search

### Deep Mode Strategy
1. **Initial Context** - Analyze logs, stack traces, correlate with code
2. **Service Discovery** - Auto-discover dependencies, check service map
3. **Observability Deep Dive** - Query APM traces, check metrics, widen log search
4. **Historical Context** - Check deployments, analyze git history, git blame
5. **Root Cause Synthesis** - Validate hypothesis across all evidence sources
6. **Cost-Aware** - Display comprehensive cost breakdown (Claude + Datadog + Agent steps)

### Typical Deep Analysis Output
```
Total Steps: 18 (deep mode)
Duration: 2m 15s

Root Cause: Database connection pool exhaustion (Confidence: 95%)

Evidence:
- Metrics: Connection pool at 100% after v2.1.3 deploy
- Git: commit abc123 changed pool size 50→10
- APM: 200ms+ latency spike post-deployment
- Logs: Errors across 3 downstream services

💰 Cost Summary
  Claude: $0.65 (125K input, 18K output tokens)
  Datadog: 16 API calls (8 logs, 3 APM, 5 metrics)
  Agent: 18 steps across 20 max
```

---

**Last Updated:** 2025-12-12
**Go Version:** 1.24+
**Claude Model:** Sonnet 4.5
**Latest Phase:** Phase 7 - Deep Analysis Mode

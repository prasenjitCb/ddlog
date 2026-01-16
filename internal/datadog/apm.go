package datadog

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/yourusername/ddlog/pkg/models"
)

// APMClient handles APM trace operations
type APMClient struct {
	auth context.Context
}

// TraceSearchRequest defines parameters for searching traces
type TraceSearchRequest struct {
	Query    string
	From     time.Time
	To       time.Time
	Limit    int
	Services []string
}

// TraceSearchResponse contains search results
type TraceSearchResponse struct {
	Traces []*Trace
	Total  int
}

// Trace represents an APM trace
type Trace struct {
	TraceID     string
	SpanCount   int
	Duration    time.Duration
	Service     string
	Resource    string
	Status      string
	StartTime   time.Time
	Spans       []*Span
	Tags        map[string]string
	Error       bool
}

// Span represents a span within a trace
type Span struct {
	SpanID      string
	TraceID     string
	ParentID    string
	Service     string
	Resource    string
	Operation   string
	Duration    time.Duration
	StartTime   time.Time
	Error       bool
	ErrorMsg    string
	ErrorType   string
	Tags        map[string]string
	Meta        map[string]interface{}
}

// SearchTraces searches for APM traces matching criteria
func (a *APMClient) SearchTraces(ctx context.Context, req *TraceSearchRequest) (*TraceSearchResponse, error) {
	if req.Limit == 0 {
		req.Limit = 10
	}

	// Build query
	query := req.Query
	if query == "" {
		query = "*"
	}

	// Add service filter if specified
	if len(req.Services) > 0 {
		for _, service := range req.Services {
			query += fmt.Sprintf(" service:%s", service)
		}
	}

	// Convert times to Unix milliseconds
	fromMs := req.From.UnixMilli()
	toMs := req.To.UnixMilli()

	// Use Datadog Traces API
	// Note: The official Go client doesn't have full trace search support yet,
	// so we'll make direct HTTP calls
	baseURL := "https://api.datadoghq.com/api/v2/traces/search"

	// Build URL with query parameters
	params := url.Values{}
	params.Add("filter[query]", query)
	params.Add("filter[from]", fmt.Sprintf("%d", fromMs))
	params.Add("filter[to]", fmt.Sprintf("%d", toMs))
	params.Add("page[limit]", fmt.Sprintf("%d", req.Limit))

	fullURL := fmt.Sprintf("%s?%s", baseURL, params.Encode())

	// Create HTTP request
	httpReq, err := http.NewRequestWithContext(ctx, "GET", fullURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Extract API key from context (set by parent Client)
	apiKey := ctx.Value("DD-API-KEY")
	appKey := ctx.Value("DD-APPLICATION-KEY")
	if apiKey != nil {
		httpReq.Header.Set("DD-API-KEY", apiKey.(string))
	}
	if appKey != nil {
		httpReq.Header.Set("DD-APPLICATION-KEY", appKey.(string))
	}

	// Make request
	httpClient := &http.Client{Timeout: 30 * time.Second}
	resp, err := httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API returned status %d: %s", resp.StatusCode, string(body))
	}

	// Parse response
	var apiResp struct {
		Data []struct {
			Type       string `json:"type"`
			ID         string `json:"id"`
			Attributes struct {
				Service   string                 `json:"service"`
				Resource  string                 `json:"resource"`
				Duration  int64                  `json:"duration"`
				StartTime int64                  `json:"start"`
				SpanCount int                    `json:"span_count"`
				Status    string                 `json:"status"`
				Tags      map[string]string      `json:"tags"`
				Meta      map[string]interface{} `json:"meta"`
			} `json:"attributes"`
		} `json:"data"`
		Meta struct {
			Page struct {
				Total int `json:"total"`
			} `json:"page"`
		} `json:"meta"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	// Convert to our trace format
	traces := make([]*Trace, 0, len(apiResp.Data))
	for _, data := range apiResp.Data {
		trace := &Trace{
			TraceID:   data.ID,
			Service:   data.Attributes.Service,
			Resource:  data.Attributes.Resource,
			Duration:  time.Duration(data.Attributes.Duration),
			SpanCount: data.Attributes.SpanCount,
			Status:    data.Attributes.Status,
			StartTime: time.UnixMilli(data.Attributes.StartTime),
			Tags:      data.Attributes.Tags,
			Error:     data.Attributes.Status == "error",
		}
		traces = append(traces, trace)
	}

	return &TraceSearchResponse{
		Traces: traces,
		Total:  apiResp.Meta.Page.Total,
	}, nil
}

// GetTrace retrieves a specific trace by ID with all its spans
func (a *APMClient) GetTrace(ctx context.Context, traceID string) (*Trace, error) {
	// Use trace detail API endpoint
	baseURL := fmt.Sprintf("https://api.datadoghq.com/api/v2/traces/%s", traceID)

	httpReq, err := http.NewRequestWithContext(ctx, "GET", baseURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Extract API key from context
	apiKey := ctx.Value("DD-API-KEY")
	appKey := ctx.Value("DD-APPLICATION-KEY")
	if apiKey != nil {
		httpReq.Header.Set("DD-API-KEY", apiKey.(string))
	}
	if appKey != nil {
		httpReq.Header.Set("DD-APPLICATION-KEY", appKey.(string))
	}

	httpClient := &http.Client{Timeout: 30 * time.Second}
	resp, err := httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API returned status %d: %s", resp.StatusCode, string(body))
	}

	// Parse trace with spans
	var apiResp struct {
		Data struct {
			Type       string `json:"type"`
			ID         string `json:"id"`
			Attributes struct {
				Service   string                 `json:"service"`
				Resource  string                 `json:"resource"`
				Duration  int64                  `json:"duration"`
				StartTime int64                  `json:"start"`
				SpanCount int                    `json:"span_count"`
				Status    string                 `json:"status"`
				Tags      map[string]string      `json:"tags"`
				Spans     []json.RawMessage      `json:"spans"`
				Meta      map[string]interface{} `json:"meta"`
			} `json:"attributes"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	trace := &Trace{
		TraceID:   apiResp.Data.ID,
		Service:   apiResp.Data.Attributes.Service,
		Resource:  apiResp.Data.Attributes.Resource,
		Duration:  time.Duration(apiResp.Data.Attributes.Duration),
		SpanCount: apiResp.Data.Attributes.SpanCount,
		Status:    apiResp.Data.Attributes.Status,
		StartTime: time.UnixMilli(apiResp.Data.Attributes.StartTime),
		Tags:      apiResp.Data.Attributes.Tags,
		Error:     apiResp.Data.Attributes.Status == "error",
		Spans:     make([]*Span, 0),
	}

	// Parse spans if available
	for _, spanData := range apiResp.Data.Attributes.Spans {
		var spanAttrs struct {
			SpanID    string                 `json:"span_id"`
			TraceID   string                 `json:"trace_id"`
			ParentID  string                 `json:"parent_id"`
			Service   string                 `json:"service"`
			Resource  string                 `json:"resource"`
			Operation string                 `json:"operation"`
			Duration  int64                  `json:"duration"`
			StartTime int64                  `json:"start"`
			Error     int                    `json:"error"`
			Meta      map[string]interface{} `json:"meta"`
			Tags      map[string]string      `json:"tags"`
		}

		if err := json.Unmarshal(spanData, &spanAttrs); err != nil {
			continue // Skip malformed spans
		}

		span := &Span{
			SpanID:    spanAttrs.SpanID,
			TraceID:   spanAttrs.TraceID,
			ParentID:  spanAttrs.ParentID,
			Service:   spanAttrs.Service,
			Resource:  spanAttrs.Resource,
			Operation: spanAttrs.Operation,
			Duration:  time.Duration(spanAttrs.Duration),
			StartTime: time.UnixMilli(spanAttrs.StartTime),
			Error:     spanAttrs.Error > 0,
			Tags:      spanAttrs.Tags,
			Meta:      spanAttrs.Meta,
		}

		// Extract error information if present
		if span.Error {
			if errMsg, ok := spanAttrs.Meta["error.msg"].(string); ok {
				span.ErrorMsg = errMsg
			}
			if errType, ok := spanAttrs.Meta["error.type"].(string); ok {
				span.ErrorType = errType
			}
		}

		trace.Spans = append(trace.Spans, span)
	}

	return trace, nil
}

// FindRelatedTraces finds traces related to a log entry
// It attempts to correlate by trace_id tag, service, timestamp, and error patterns
func (a *APMClient) FindRelatedTraces(ctx context.Context, logEntry *models.LogEntry) ([]*Trace, error) {
	// Try to extract trace ID from log attributes
	var traceID string
	for key, value := range logEntry.Attributes {
		if key == "trace_id" || key == "dd.trace_id" {
			if strVal, ok := value.(string); ok {
				traceID = strVal
				break
			}
		}
	}

	// If we have a trace ID, get that specific trace
	if traceID != "" {
		trace, err := a.GetTrace(ctx, traceID)
		if err == nil && trace != nil {
			return []*Trace{trace}, nil
		}
	}

	// Otherwise, search by service and time window around the log
	service := ""
	if svc, ok := logEntry.Attributes["service"].(string); ok {
		service = svc
	}

	if service == "" {
		return []*Trace{}, nil
	}

	// Search for traces in ±5 minute window
	logTime := logEntry.Timestamp
	req := &TraceSearchRequest{
		Query:    "status:error",
		Services: []string{service},
		From:     logTime.Add(-5 * time.Minute),
		To:       logTime.Add(5 * time.Minute),
		Limit:    10,
	}

	resp, err := a.SearchTraces(ctx, req)
	if err != nil {
		return nil, err
	}

	return resp.Traces, nil
}

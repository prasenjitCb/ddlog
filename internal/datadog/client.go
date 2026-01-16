package datadog

import (
	"context"
	"fmt"
	"time"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadog"
	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/yourusername/ddlog/pkg/models"
)

// Client wraps the Datadog API client for logs operations
type Client struct {
	apiClient     *datadog.APIClient
	auth          context.Context
	configuration *datadog.Configuration

	// Deep mode components
	APM        *APMClient
	Metrics    *MetricsClient
	ServiceMap *ServiceMapClient
}

// NewClient creates a new Datadog client
func NewClient(apiKey, appKey, site string) (*Client, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("API key is required")
	}
	if appKey == "" {
		return nil, fmt.Errorf("APP key is required")
	}

	// Create configuration
	configuration := datadog.NewConfiguration()
	if site != "" {
		configuration.Host = fmt.Sprintf("api.%s", site)
	}

	// Create API client
	apiClient := datadog.NewAPIClient(configuration)

	// Create auth context
	auth := context.WithValue(
		context.Background(),
		datadog.ContextAPIKeys,
		map[string]datadog.APIKey{
			"apiKeyAuth": {
				Key: apiKey,
			},
			"appKeyAuth": {
				Key: appKey,
			},
		},
	)

	// Add API keys to context for direct HTTP calls in APM/Metrics
	authWithKeys := context.WithValue(auth, "DD-API-KEY", apiKey)
	authWithKeys = context.WithValue(authWithKeys, "DD-APPLICATION-KEY", appKey)

	// Initialize deep mode clients
	apmClient := &APMClient{
		auth: authWithKeys,
	}

	metricsClient := &MetricsClient{
		auth: authWithKeys,
	}

	serviceMapClient := &ServiceMapClient{
		apmClient: apmClient,
	}

	return &Client{
		apiClient:     apiClient,
		auth:          auth,
		configuration: configuration,
		APM:           apmClient,
		Metrics:       metricsClient,
		ServiceMap:    serviceMapClient,
	}, nil
}

// SetHost sets a custom host for the API client (useful for testing)
func (c *Client) SetHost(host string) {
	c.configuration.Host = host
	c.apiClient = datadog.NewAPIClient(c.configuration)
}

// SearchLogs searches for logs using the Logs API v2
func (c *Client) SearchLogs(ctx context.Context, req *SearchRequest) (*models.SearchResponse, error) {
	logsAPI := datadogV2.NewLogsApi(c.apiClient)

	// Build the search request
	body := datadogV2.NewLogsListRequestWithDefaults()

	// Build filter
	filter := datadogV2.NewLogsQueryFilter()
	filter.SetQuery(req.Query)
	// Convert to UTC and format as RFC3339 (Datadog expects UTC timestamps)
	filter.SetFrom(req.From.UTC().Format(time.RFC3339))
	filter.SetTo(req.To.UTC().Format(time.RFC3339))

	body.SetFilter(*filter)

	// Set page options
	page := datadogV2.NewLogsListRequestPage()
	page.SetLimit(int32(req.Limit))
	if req.StartAt != "" {
		page.SetCursor(req.StartAt)
	}
	body.SetPage(*page)

	// Set sort order
	if req.Sort != "" {
		body.SetSort(datadogV2.LogsSort(req.Sort))
	}

	// Use auth context
	authCtx := context.WithValue(ctx, datadog.ContextAPIKeys, c.auth.Value(datadog.ContextAPIKeys))

	// Execute search
	resp, httpResp, err := logsAPI.ListLogs(authCtx, *datadogV2.NewListLogsOptionalParameters().WithBody(*body))
	if err != nil {
		return nil, fmt.Errorf("failed to search logs: %w", err)
	}
	defer httpResp.Body.Close()

	// Convert response to our model
	searchResp := &models.SearchResponse{
		Logs:   make([]*models.LogEntry, 0),
		Status: "ok",
	}

	if resp.Data != nil {
		for _, log := range resp.Data {
			entry := c.convertLogToModel(&log)
			searchResp.Logs = append(searchResp.Logs, entry)
		}
	}

	// Handle pagination
	if resp.Meta != nil && resp.Meta.Page != nil && resp.Meta.Page.After != nil {
		searchResp.NextID = *resp.Meta.Page.After
	}

	return searchResp, nil
}

// GetLog retrieves a single log by ID by searching for it
func (c *Client) GetLog(ctx context.Context, logID string) (*models.LogEntry, error) {
	// Search for log by ID
	req := &SearchRequest{
		Query: fmt.Sprintf("@_id:%s", logID),
		Limit: 1,
	}

	resp, err := c.SearchLogs(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to get log: %w", err)
	}

	if len(resp.Logs) == 0 {
		return nil, fmt.Errorf("log not found")
	}

	return resp.Logs[0], nil
}

// convertLogToModel converts a Datadog log to our model
func (c *Client) convertLogToModel(log *datadogV2.Log) *models.LogEntry {
	entry := &models.LogEntry{
		Attributes: make(map[string]interface{}),
		Tags:       make([]string, 0),
	}

	if log.Id != nil {
		entry.ID = *log.Id
	}

	if log.Attributes != nil {
		attrs := log.Attributes

		// Extract common fields
		if attrs.Timestamp != nil {
			entry.Timestamp = *attrs.Timestamp
		}

		if attrs.Service != nil {
			entry.Service = *attrs.Service
		}

		if attrs.Message != nil {
			entry.Message = *attrs.Message
		}

		if attrs.Status != nil {
			entry.Status = *attrs.Status
		}

		if attrs.Host != nil {
			entry.Host = *attrs.Host
		}

		if attrs.Tags != nil {
			entry.Tags = attrs.Tags
		}

		// Extract custom attributes
		if attrs.Attributes != nil {
			for k, v := range attrs.Attributes {
				entry.Attributes[k] = v

				// Check for stack trace in attributes
				if k == "error.stack" || k == "stack_trace" || k == "stacktrace" {
					if str, ok := v.(string); ok {
						entry.StackTrace = str
					}
				}
			}
		}
	}

	return entry
}

package datadog

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// MetricsClient handles metrics operations
type MetricsClient struct {
	auth context.Context
}

// MetricsQuery defines parameters for querying metrics
type MetricsQuery struct {
	Query    string // e.g., "avg:error.rate{service:api}"
	From     time.Time
	To       time.Time
	Interval int // seconds
}

// MetricSeries represents a time series of metric data
type MetricSeries struct {
	Metric     string
	Points     []MetricPoint
	Tags       []string
	Aggregator string
	Scope      string
	Unit       string
}

// MetricPoint represents a single data point
type MetricPoint struct {
	Timestamp time.Time
	Value     float64
}

// ServiceHealthMetrics contains service health indicators
type ServiceHealthMetrics struct {
	Service        string
	ErrorRate      float64
	RequestRate    float64
	P50Latency     float64
	P95Latency     float64
	P99Latency     float64
	Status         string // "healthy", "degraded", "critical"
	LastChecked    time.Time
}

// QueryMetrics queries metrics and returns time series data
func (m *MetricsClient) QueryMetrics(ctx context.Context, query *MetricsQuery) ([]*MetricSeries, error) {
	if query.Interval == 0 {
		query.Interval = 60 // Default 1 minute
	}

	// Use Datadog Metrics Query API
	baseURL := "https://api.datadoghq.com/api/v1/query"

	// Build URL with query parameters
	params := url.Values{}
	params.Add("query", query.Query)
	params.Add("from", fmt.Sprintf("%d", query.From.Unix()))
	params.Add("to", fmt.Sprintf("%d", query.To.Unix()))

	fullURL := fmt.Sprintf("%s?%s", baseURL, params.Encode())

	// Create HTTP request
	httpReq, err := http.NewRequestWithContext(ctx, "GET", fullURL, nil)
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
		Status string `json:"status"`
		Series []struct {
			Metric     string      `json:"metric"`
			Scope      string      `json:"scope"`
			Aggregator string      `json:"aggr"`
			TagSet     []string    `json:"tag_set"`
			Unit       interface{} `json:"unit"`
			Pointlist  [][]float64 `json:"pointlist"`
		} `json:"series"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	if apiResp.Status != "ok" {
		return nil, fmt.Errorf("API returned status: %s", apiResp.Status)
	}

	// Convert to our format
	series := make([]*MetricSeries, 0, len(apiResp.Series))
	for _, s := range apiResp.Series {
		ms := &MetricSeries{
			Metric:     s.Metric,
			Scope:      s.Scope,
			Aggregator: s.Aggregator,
			Tags:       s.TagSet,
			Points:     make([]MetricPoint, 0, len(s.Pointlist)),
		}

		// Convert unit to string if present
		if s.Unit != nil {
			if unitStr, ok := s.Unit.(string); ok {
				ms.Unit = unitStr
			}
		}

		// Convert pointlist to MetricPoints
		for _, point := range s.Pointlist {
			if len(point) == 2 {
				ms.Points = append(ms.Points, MetricPoint{
					Timestamp: time.Unix(int64(point[0]/1000), 0),
					Value:     point[1],
				})
			}
		}

		series = append(series, ms)
	}

	return series, nil
}

// GetErrorRate calculates the error rate for a service
func (m *MetricsClient) GetErrorRate(ctx context.Context, service string, from, to time.Time) (float64, error) {
	query := &MetricsQuery{
		Query: fmt.Sprintf("sum:trace.web.request.errors{service:%s}.as_rate()", service),
		From:  from,
		To:    to,
	}

	series, err := m.QueryMetrics(ctx, query)
	if err != nil {
		return 0, err
	}

	if len(series) == 0 || len(series[0].Points) == 0 {
		return 0, nil
	}

	// Calculate average error rate across the time period
	var total float64
	count := 0
	for _, point := range series[0].Points {
		total += point.Value
		count++
	}

	if count == 0 {
		return 0, nil
	}

	return total / float64(count), nil
}

// GetLatencyPercentiles gets latency percentiles for a service
func (m *MetricsClient) GetLatencyPercentiles(ctx context.Context, service string, from, to time.Time) (map[string]float64, error) {
	percentiles := map[string]string{
		"p50": "p50",
		"p95": "p95",
		"p99": "p99",
	}

	results := make(map[string]float64)

	for key, percentile := range percentiles {
		query := &MetricsQuery{
			Query: fmt.Sprintf("avg:trace.web.request.duration.by.service.%s{service:%s}", percentile, service),
			From:  from,
			To:    to,
		}

		series, err := m.QueryMetrics(ctx, query)
		if err != nil {
			// Try alternative metric name
			query.Query = fmt.Sprintf("avg:trace.request.duration.by.service.%s{service:%s}", percentile, service)
			series, err = m.QueryMetrics(ctx, query)
			if err != nil {
				continue // Skip this percentile if unavailable
			}
		}

		if len(series) > 0 && len(series[0].Points) > 0 {
			// Get the last value
			lastPoint := series[0].Points[len(series[0].Points)-1]
			results[key] = lastPoint.Value
		}
	}

	return results, nil
}

// GetServiceHealth retrieves comprehensive health metrics for a service
func (m *MetricsClient) GetServiceHealth(ctx context.Context, service string) (*ServiceHealthMetrics, error) {
	to := time.Now()
	from := to.Add(-1 * time.Hour)

	health := &ServiceHealthMetrics{
		Service:     service,
		LastChecked: time.Now(),
		Status:      "healthy",
	}

	// Get error rate
	errorRate, err := m.GetErrorRate(ctx, service, from, to)
	if err == nil {
		health.ErrorRate = errorRate
	}

	// Get request rate
	reqQuery := &MetricsQuery{
		Query: fmt.Sprintf("sum:trace.web.request{service:%s}.as_count()", service),
		From:  from,
		To:    to,
	}
	reqSeries, err := m.QueryMetrics(ctx, reqQuery)
	if err == nil && len(reqSeries) > 0 && len(reqSeries[0].Points) > 0 {
		// Calculate requests per second
		var total float64
		for _, point := range reqSeries[0].Points {
			total += point.Value
		}
		duration := to.Sub(from).Seconds()
		health.RequestRate = total / duration
	}

	// Get latency percentiles
	latencies, err := m.GetLatencyPercentiles(ctx, service, from, to)
	if err == nil {
		if p50, ok := latencies["p50"]; ok {
			health.P50Latency = p50
		}
		if p95, ok := latencies["p95"]; ok {
			health.P95Latency = p95
		}
		if p99, ok := latencies["p99"]; ok {
			health.P99Latency = p99
		}
	}

	// Determine status based on metrics
	if health.ErrorRate > 0.05 { // >5% error rate
		health.Status = "critical"
	} else if health.ErrorRate > 0.01 { // >1% error rate
		health.Status = "degraded"
	} else if health.P99Latency > 5000 { // >5s p99 latency
		health.Status = "degraded"
	}

	return health, nil
}

// GetMetricTimeSeries gets a simple time series for a metric
func (m *MetricsClient) GetMetricTimeSeries(ctx context.Context, metric, service string, from, to time.Time) ([]*MetricPoint, error) {
	query := &MetricsQuery{
		Query: fmt.Sprintf("avg:%s{service:%s}", metric, service),
		From:  from,
		To:    to,
	}

	series, err := m.QueryMetrics(ctx, query)
	if err != nil {
		return nil, err
	}

	if len(series) == 0 {
		return []*MetricPoint{}, nil
	}

	// Convert to pointers
	points := make([]*MetricPoint, len(series[0].Points))
	for i := range series[0].Points {
		points[i] = &series[0].Points[i]
	}

	return points, nil
}

// CompareMetricAcrossTimeWindows compares a metric between two time windows
func (m *MetricsClient) CompareMetricAcrossTimeWindows(ctx context.Context, metric, service string, window1Start, window1End, window2Start, window2End time.Time) (float64, float64, error) {
	// Get metric for window 1
	query1 := &MetricsQuery{
		Query: fmt.Sprintf("avg:%s{service:%s}", metric, service),
		From:  window1Start,
		To:    window1End,
	}
	series1, err := m.QueryMetrics(ctx, query1)
	if err != nil {
		return 0, 0, err
	}

	// Get metric for window 2
	query2 := &MetricsQuery{
		Query: fmt.Sprintf("avg:%s{service:%s}", metric, service),
		From:  window2Start,
		To:    window2End,
	}
	series2, err := m.QueryMetrics(ctx, query2)
	if err != nil {
		return 0, 0, err
	}

	// Calculate average for window 1
	var avg1 float64
	if len(series1) > 0 && len(series1[0].Points) > 0 {
		var total float64
		for _, point := range series1[0].Points {
			total += point.Value
		}
		avg1 = total / float64(len(series1[0].Points))
	}

	// Calculate average for window 2
	var avg2 float64
	if len(series2) > 0 && len(series2[0].Points) > 0 {
		var total float64
		for _, point := range series2[0].Points {
			total += point.Value
		}
		avg2 = total / float64(len(series2[0].Points))
	}

	return avg1, avg2, nil
}

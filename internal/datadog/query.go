package datadog

import (
	"fmt"
	"strings"
	"time"
)

// QueryBuilder helps build Datadog log search queries
type QueryBuilder struct {
	query   string
	from    time.Time
	to      time.Time
	service string
	status  string
	host    string
	source  string
	tags    []string
	limit   int
}

// NewQueryBuilder creates a new query builder
func NewQueryBuilder() *QueryBuilder {
	return &QueryBuilder{
		limit: 100, // Default limit
		to:    time.Now(),
		from:  time.Now().Add(-1 * time.Hour), // Default: last hour
	}
}

// WithQuery sets the base query string
func (qb *QueryBuilder) WithQuery(query string) *QueryBuilder {
	qb.query = query
	return qb
}

// WithService filters by service name
func (qb *QueryBuilder) WithService(service string) *QueryBuilder {
	qb.service = service
	return qb
}

// WithStatus filters by log status (info, warning, error, etc.)
func (qb *QueryBuilder) WithStatus(status string) *QueryBuilder {
	qb.status = status
	return qb
}

// WithHost filters by host name
func (qb *QueryBuilder) WithHost(host string) *QueryBuilder {
	qb.host = host
	return qb
}

// WithSource filters by log source
func (qb *QueryBuilder) WithSource(source string) *QueryBuilder {
	qb.source = source
	return qb
}

// WithTags adds tags to filter by
func (qb *QueryBuilder) WithTags(tags ...string) *QueryBuilder {
	qb.tags = append(qb.tags, tags...)
	return qb
}

// WithTimeRange sets the time range for the query
func (qb *QueryBuilder) WithTimeRange(from, to time.Time) *QueryBuilder {
	qb.from = from
	qb.to = to
	return qb
}

// WithLimit sets the maximum number of results
func (qb *QueryBuilder) WithLimit(limit int) *QueryBuilder {
	qb.limit = limit
	return qb
}

// Build constructs the final query string
func (qb *QueryBuilder) Build() string {
	var parts []string

	// Add base query if provided
	if qb.query != "" {
		parts = append(parts, qb.query)
	}

	// Add service filter
	if qb.service != "" {
		parts = append(parts, fmt.Sprintf("service:%s", qb.service))
	}

	// Add status filter
	if qb.status != "" {
		parts = append(parts, fmt.Sprintf("status:%s", qb.status))
	}

	// Add host filter
	if qb.host != "" {
		parts = append(parts, fmt.Sprintf("host:%s", qb.host))
	}

	// Add source filter
	if qb.source != "" {
		parts = append(parts, fmt.Sprintf("source:%s", qb.source))
	}

	// Add tags
	for _, tag := range qb.tags {
		parts = append(parts, fmt.Sprintf("tags:%s", tag))
	}

	// Join all parts with AND
	if len(parts) == 0 {
		return "*"
	}

	return strings.Join(parts, " ")
}

// BuildRequest creates a SearchRequest from the query builder
func (qb *QueryBuilder) BuildRequest() *SearchRequest {
	return &SearchRequest{
		Query: qb.Build(),
		From:  qb.from,
		To:    qb.to,
		Limit: qb.limit,
		Sort:  "desc", // Default to descending (newest first)
	}
}

// ParseTimeRange parses a human-readable time range (e.g., "1h", "30m", "2d")
func ParseTimeRange(duration string) (time.Time, time.Time, error) {
	d, err := time.ParseDuration(duration)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("invalid duration: %w", err)
	}

	to := time.Now()
	from := to.Add(-d)

	return from, to, nil
}

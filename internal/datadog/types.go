package datadog

import "time"

// SearchRequest represents a Datadog logs search request
type SearchRequest struct {
	Query   string    `json:"query"`
	From    time.Time `json:"from"`
	To      time.Time `json:"to"`
	Limit   int       `json:"limit"`
	Sort    string    `json:"sort"`
	StartAt string    `json:"startAt,omitempty"`
}

// SearchOptions contains optional parameters for search
type SearchOptions struct {
	Service string
	Status  string
	Host    string
	Source  string
	Tags    []string
}

package cache

import "time"

// Entry represents a cache entry with metadata
type Entry struct {
	Key       string    `json:"key"`
	Value     []byte    `json:"value"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
	Size      int64     `json:"size"` // Size in bytes
}

// IsExpired checks if the cache entry has expired
func (e *Entry) IsExpired() bool {
	return time.Now().After(e.ExpiresAt)
}

// Stats represents cache statistics
type Stats struct {
	Entries      int   `json:"entries"`
	TotalSize    int64 `json:"total_size"`    // bytes
	ExpiredCount int   `json:"expired_count"`
	CacheDir     string `json:"cache_dir"`
}

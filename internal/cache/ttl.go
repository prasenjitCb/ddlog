package cache

import (
	"context"
	"time"
)

// TTLManager manages automatic pruning of expired cache entries
type TTLManager struct {
	cache    Cache
	interval time.Duration
	stopCh   chan struct{}
}

// NewTTLManager creates a new TTL manager
func NewTTLManager(cache Cache, interval time.Duration) *TTLManager {
	return &TTLManager{
		cache:    cache,
		interval: interval,
		stopCh:   make(chan struct{}),
	}
}

// Start begins the TTL management process
func (tm *TTLManager) Start(ctx context.Context) {
	ticker := time.NewTicker(tm.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			if err := tm.pruneExpired(ctx); err != nil {
				// Log error but continue
				// In a production system, you'd use proper logging here
			}
		case <-tm.stopCh:
			return
		case <-ctx.Done():
			return
		}
	}
}

// Stop stops the TTL manager
func (tm *TTLManager) Stop() {
	close(tm.stopCh)
}

// pruneExpired removes all expired entries from the cache
func (tm *TTLManager) pruneExpired(ctx context.Context) error {
	return tm.cache.Prune(ctx)
}

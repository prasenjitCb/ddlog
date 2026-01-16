package cache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var (
	ErrCacheNotFound = errors.New("cache entry not found")
	ErrCacheExpired  = errors.New("cache entry expired")
)

// DiskCache implements the Cache interface using disk storage
type DiskCache struct {
	basePath   string
	defaultTTL time.Duration
	mu         sync.RWMutex
}

// NewDiskCache creates a new disk-based cache
func NewDiskCache(basePath string, defaultTTL time.Duration) (*DiskCache, error) {
	// Create cache directory if it doesn't exist
	if err := os.MkdirAll(basePath, 0755); err != nil {
		return nil, fmt.Errorf("failed to create cache directory: %w", err)
	}

	return &DiskCache{
		basePath:   basePath,
		defaultTTL: defaultTTL,
	}, nil
}

// Get retrieves a value from the cache
func (dc *DiskCache) Get(ctx context.Context, key string) (*Entry, error) {
	dc.mu.RLock()
	defer dc.mu.RUnlock()

	cachePath := dc.getCachePath(key)

	// Check if file exists
	if _, err := os.Stat(cachePath); os.IsNotExist(err) {
		return nil, ErrCacheNotFound
	}

	// Read the cache file
	data, err := os.ReadFile(cachePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read cache file: %w", err)
	}

	// Unmarshal the entry
	var entry Entry
	if err := json.Unmarshal(data, &entry); err != nil {
		return nil, fmt.Errorf("failed to unmarshal cache entry: %w", err)
	}

	// Check if expired
	if entry.IsExpired() {
		// Clean up expired entry
		os.Remove(cachePath)
		return nil, ErrCacheExpired
	}

	return &entry, nil
}

// Set stores a value in the cache with the given TTL
func (dc *DiskCache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	dc.mu.Lock()
	defer dc.mu.Unlock()

	if ttl == 0 {
		ttl = dc.defaultTTL
	}

	entry := Entry{
		Key:       key,
		Value:     value,
		CreatedAt: time.Now(),
		ExpiresAt: time.Now().Add(ttl),
		Size:      int64(len(value)),
	}

	// Marshal the entry
	data, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("failed to marshal cache entry: %w", err)
	}

	// Write to file
	cachePath := dc.getCachePath(key)
	cacheDir := filepath.Dir(cachePath)

	// Create directory if it doesn't exist
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		return fmt.Errorf("failed to create cache subdirectory: %w", err)
	}

	if err := os.WriteFile(cachePath, data, 0644); err != nil {
		return fmt.Errorf("failed to write cache file: %w", err)
	}

	return nil
}

// Delete removes a value from the cache
func (dc *DiskCache) Delete(ctx context.Context, key string) error {
	dc.mu.Lock()
	defer dc.mu.Unlock()

	cachePath := dc.getCachePath(key)
	if err := os.Remove(cachePath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to delete cache file: %w", err)
	}

	return nil
}

// Clear removes all entries from the cache
func (dc *DiskCache) Clear(ctx context.Context) error {
	dc.mu.Lock()
	defer dc.mu.Unlock()

	if err := os.RemoveAll(dc.basePath); err != nil {
		return fmt.Errorf("failed to clear cache: %w", err)
	}

	// Recreate the base directory
	if err := os.MkdirAll(dc.basePath, 0755); err != nil {
		return fmt.Errorf("failed to recreate cache directory: %w", err)
	}

	return nil
}

// Stats returns cache statistics
func (dc *DiskCache) Stats(ctx context.Context) (*Stats, error) {
	dc.mu.RLock()
	defer dc.mu.RUnlock()

	stats := &Stats{
		CacheDir: dc.basePath,
	}

	err := filepath.Walk(dc.basePath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Skip directories
		if info.IsDir() {
			return nil
		}

		// Read and check if entry is expired
		data, err := os.ReadFile(path)
		if err != nil {
			return nil // Skip files we can't read
		}

		var entry Entry
		if err := json.Unmarshal(data, &entry); err != nil {
			return nil // Skip invalid entries
		}

		stats.Entries++
		stats.TotalSize += entry.Size

		if entry.IsExpired() {
			stats.ExpiredCount++
		}

		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("failed to calculate stats: %w", err)
	}

	return stats, nil
}

// Prune removes expired entries
func (dc *DiskCache) Prune(ctx context.Context) error {
	dc.mu.Lock()
	defer dc.mu.Unlock()

	var pruneErrors []error

	err := filepath.Walk(dc.basePath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Skip directories
		if info.IsDir() {
			return nil
		}

		// Read entry
		data, err := os.ReadFile(path)
		if err != nil {
			return nil // Skip files we can't read
		}

		var entry Entry
		if err := json.Unmarshal(data, &entry); err != nil {
			return nil // Skip invalid entries
		}

		// Remove if expired
		if entry.IsExpired() {
			if err := os.Remove(path); err != nil {
				pruneErrors = append(pruneErrors, err)
			}
		}

		return nil
	})

	if err != nil {
		return fmt.Errorf("failed to prune cache: %w", err)
	}

	if len(pruneErrors) > 0 {
		return fmt.Errorf("failed to remove some expired entries: %v", pruneErrors)
	}

	return nil
}

// getCachePath returns the file path for a given cache key
func (dc *DiskCache) getCachePath(key string) string {
	hash := dc.generateKey(key)
	// Use first 2 chars as subdirectory for better file system distribution
	prefix := hash[:2]
	return filepath.Join(dc.basePath, prefix, hash+".json")
}

// generateKey generates a SHA256 hash for the cache key
func (dc *DiskCache) generateKey(input string) string {
	h := sha256.New()
	h.Write([]byte(input))
	return hex.EncodeToString(h.Sum(nil))
}

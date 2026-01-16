package git

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
)

// Client manages git repository operations and caching
type Client struct {
	cacheDir string
	verbose  bool
}

// NewClient creates a new git client
func NewClient(cacheDir string, verbose bool) (*Client, error) {
	// Ensure cache directory exists
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create cache directory: %w", err)
	}

	return &Client{
		cacheDir: cacheDir,
		verbose:  verbose,
	}, nil
}

// CloneOrOpen clones a repository or opens an existing cached copy
func (c *Client) CloneOrOpen(ctx context.Context, url string, opts CloneOptions) (*CloneResult, error) {
	// Generate cache path based on URL
	cachePath := c.getCachePath(url, opts.Branch)

	// Check if already cached
	if _, err := os.Stat(cachePath); err == nil {
		if c.verbose {
			fmt.Printf("Using cached repository at %s\n", cachePath)
		}

		// Update last used time
		c.updateCacheEntry(url, cachePath, opts.Branch)

		// Get repository info
		repo, err := git.PlainOpen(cachePath)
		if err != nil {
			return nil, fmt.Errorf("failed to open cached repository: %w", err)
		}

		return c.buildCloneResult(repo, cachePath, url)
	}

	// Clone the repository
	if c.verbose {
		fmt.Printf("Cloning repository %s...\n", url)
	}

	result, err := c.clone(ctx, url, cachePath, opts)
	if err != nil {
		return nil, err
	}

	// Save cache entry
	c.saveCacheEntry(url, cachePath, opts.Branch, result.CommitHash)

	return result, nil
}

// GetRepositoryInfo returns information about a repository
func (c *Client) GetRepositoryInfo(localPath string) (*RepositoryInfo, error) {
	repo, err := git.PlainOpen(localPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open repository: %w", err)
	}

	// Get current branch
	head, err := repo.Head()
	if err != nil {
		return nil, fmt.Errorf("failed to get HEAD: %w", err)
	}

	// Get commit info
	commit, err := repo.CommitObject(head.Hash())
	if err != nil {
		return nil, fmt.Errorf("failed to get commit: %w", err)
	}

	// Get remotes
	remotes, err := repo.Remotes()
	if err != nil {
		return nil, fmt.Errorf("failed to get remotes: %w", err)
	}

	remoteURLs := make([]string, 0, len(remotes))
	for _, remote := range remotes {
		config := remote.Config()
		if len(config.URLs) > 0 {
			remoteURLs = append(remoteURLs, config.URLs[0])
		}
	}

	// Get tags
	tagRefs, err := repo.Tags()
	if err != nil {
		return nil, fmt.Errorf("failed to get tags: %w", err)
	}

	tags := make([]string, 0)
	err = tagRefs.ForEach(func(ref *plumbing.Reference) error {
		tags = append(tags, ref.Name().Short())
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to iterate tags: %w", err)
	}

	// Check if working tree is clean
	worktree, err := repo.Worktree()
	if err != nil {
		return nil, fmt.Errorf("failed to get worktree: %w", err)
	}

	status, err := worktree.Status()
	if err != nil {
		return nil, fmt.Errorf("failed to get status: %w", err)
	}

	info := &RepositoryInfo{
		LocalPath:     localPath,
		CurrentBranch: head.Name().Short(),
		HeadCommit: &CommitInfo{
			Hash:      commit.Hash.String(),
			ShortHash: commit.Hash.String()[:7],
			Author:    commit.Author.Name,
			Email:     commit.Author.Email,
			Message:   commit.Message,
			Timestamp: commit.Author.When,
		},
		Remotes:  remoteURLs,
		Tags:     tags,
		IsClean:  status.IsClean(),
		Metadata: make(map[string]string),
	}

	if len(remoteURLs) > 0 {
		info.URL = remoteURLs[0]
	}

	return info, nil
}

// ListCached returns all cached repositories
func (c *Client) ListCached() ([]*CacheEntry, error) {
	entries := make([]*CacheEntry, 0)

	reposDir := filepath.Join(c.cacheDir, "repos")
	if _, err := os.Stat(reposDir); os.IsNotExist(err) {
		return entries, nil
	}

	// Read all subdirectories
	err := filepath.Walk(reposDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}

		if !info.IsDir() && info.Name() == ".cache_entry.json" {
			data, err := os.ReadFile(path)
			if err != nil {
				return nil
			}

			var entry CacheEntry
			if err := json.Unmarshal(data, &entry); err != nil {
				return nil
			}

			entries = append(entries, &entry)
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	return entries, nil
}

// Cleanup removes old or large cached repositories
func (c *Client) Cleanup(opts CleanupOptions) ([]string, error) {
	removed := make([]string, 0)

	entries, err := c.ListCached()
	if err != nil {
		return nil, err
	}

	now := time.Now()
	var totalSize int64

	for _, entry := range entries {
		shouldRemove := false

		// Check age
		if opts.OlderThan > 0 && now.Sub(entry.LastUsed) > opts.OlderThan {
			shouldRemove = true
		}

		// Check total size
		totalSize += entry.SizeBytes
		if opts.MaxSize > 0 && totalSize > opts.MaxSize {
			shouldRemove = true
		}

		if shouldRemove {
			if opts.DryRun {
				removed = append(removed, entry.Path)
			} else {
				if err := os.RemoveAll(entry.Path); err != nil {
					if c.verbose {
						fmt.Printf("Warning: failed to remove %s: %v\n", entry.Path, err)
					}
				} else {
					removed = append(removed, entry.Path)
					totalSize -= entry.SizeBytes
				}
			}
		}
	}

	return removed, nil
}

// getCachePath generates a cache path for a repository URL
func (c *Client) getCachePath(url, branch string) string {
	// Hash the URL and branch to create a unique directory name
	hash := sha256.Sum256([]byte(url + ":" + branch))
	dirName := fmt.Sprintf("%x", hash[:8])

	return filepath.Join(c.cacheDir, "repos", dirName)
}

// buildCloneResult creates a CloneResult from a repository
func (c *Client) buildCloneResult(repo *git.Repository, path, url string) (*CloneResult, error) {
	head, err := repo.Head()
	if err != nil {
		return nil, fmt.Errorf("failed to get HEAD: %w", err)
	}

	// Calculate repository size
	var size int64
	filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			size += info.Size()
		}
		return nil
	})

	return &CloneResult{
		URL:        url,
		LocalPath:  path,
		Branch:     head.Name().Short(),
		CommitHash: head.Hash().String(),
		ClonedAt:   time.Now(),
		Size:       size,
	}, nil
}

// updateCacheEntry updates the last used time for a cache entry
func (c *Client) updateCacheEntry(url, path, branch string) {
	entryPath := filepath.Join(path, ".cache_entry.json")

	var entry CacheEntry
	if data, err := os.ReadFile(entryPath); err == nil {
		json.Unmarshal(data, &entry)
	}

	entry.LastUsed = time.Now()

	data, _ := json.MarshalIndent(entry, "", "  ")
	os.WriteFile(entryPath, data, 0644)
}

// saveCacheEntry saves metadata about a cached repository
func (c *Client) saveCacheEntry(url, path, branch, hash string) {
	var size int64
	filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			size += info.Size()
		}
		return nil
	})

	entry := CacheEntry{
		URL:       url,
		Path:      path,
		Hash:      hash,
		Branch:    branch,
		CachedAt:  time.Now(),
		LastUsed:  time.Now(),
		SizeBytes: size,
	}

	data, _ := json.MarshalIndent(entry, "", "  ")
	entryPath := filepath.Join(path, ".cache_entry.json")
	os.WriteFile(entryPath, data, 0644)
}

// GetHistoryAnalyzer creates a history analyzer for a repository
func (c *Client) GetHistoryAnalyzer(repoPath string) (*HistoryAnalyzer, error) {
	return NewHistoryAnalyzer(repoPath)
}

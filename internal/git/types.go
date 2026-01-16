package git

import "time"

// CloneOptions configures repository cloning
type CloneOptions struct {
	URL            string            // Git repository URL (HTTPS or SSH)
	Branch         string            // Specific branch to clone (empty = default)
	Depth          int               // Shallow clone depth (0 = full clone)
	Auth           *AuthConfig       // Authentication configuration
	Progress       bool              // Show progress output
	Timeout        time.Duration     // Clone timeout
}

// AuthConfig holds authentication credentials
type AuthConfig struct {
	Username   string // Username for HTTPS or SSH
	Password   string // Password or access token for HTTPS
	SSHKeyPath string // Path to SSH private key
	SSHKeyPass string // SSH key passphrase
}

// CloneResult contains information about a cloned repository
type CloneResult struct {
	URL        string    `json:"url"`
	LocalPath  string    `json:"local_path"`
	Branch     string    `json:"branch"`
	CommitHash string    `json:"commit_hash"`
	ClonedAt   time.Time `json:"cloned_at"`
	Size       int64     `json:"size_bytes"`
}

// RepositoryInfo contains metadata about a git repository
type RepositoryInfo struct {
	URL          string            `json:"url"`
	LocalPath    string            `json:"local_path"`
	CurrentBranch string           `json:"current_branch"`
	HeadCommit   *CommitInfo       `json:"head_commit"`
	Remotes      []string          `json:"remotes"`
	Tags         []string          `json:"tags"`
	IsClean      bool              `json:"is_clean"`
	Metadata     map[string]string `json:"metadata"`
}

// CommitInfo contains information about a git commit
type CommitInfo struct {
	Hash      string    `json:"hash"`
	ShortHash string    `json:"short_hash"`
	Author    string    `json:"author"`
	Email     string    `json:"email"`
	Message   string    `json:"message"`
	Timestamp time.Time `json:"timestamp"`
}

// CacheEntry represents a cached repository
type CacheEntry struct {
	URL       string    `json:"url"`
	Path      string    `json:"path"`
	Hash      string    `json:"hash"`
	Branch    string    `json:"branch"`
	CachedAt  time.Time `json:"cached_at"`
	LastUsed  time.Time `json:"last_used"`
	SizeBytes int64     `json:"size_bytes"`
}

// CleanupOptions configures repository cleanup
type CleanupOptions struct {
	OlderThan time.Duration // Remove repos older than this
	MaxSize   int64         // Remove if total size exceeds this (bytes)
	DryRun    bool          // Don't actually delete, just report
}

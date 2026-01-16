package git

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/go-git/go-git/v5/plumbing/transport/ssh"
)

// clone performs the actual git clone operation
func (c *Client) clone(ctx context.Context, url, path string, opts CloneOptions) (*CloneResult, error) {
	// Prepare clone options
	cloneOpts := &git.CloneOptions{
		URL: url,
	}

	// Set branch if specified
	if opts.Branch != "" {
		cloneOpts.ReferenceName = plumbing.NewBranchReferenceName(opts.Branch)
		cloneOpts.SingleBranch = true
	}

	// Set depth for shallow clone
	if opts.Depth > 0 {
		cloneOpts.Depth = opts.Depth
	}

	// Setup authentication
	if opts.Auth != nil {
		auth, err := c.buildAuth(opts.Auth, url)
		if err != nil {
			return nil, fmt.Errorf("failed to setup authentication: %w", err)
		}
		cloneOpts.Auth = auth
	}

	// Setup progress reporting
	if opts.Progress && c.verbose {
		cloneOpts.Progress = os.Stdout
	}

	// Apply timeout
	if opts.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.Timeout)
		defer cancel()
	}

	// Perform clone with context
	repo, err := git.PlainCloneContext(ctx, path, false, cloneOpts)
	if err != nil {
		// Clean up partial clone on failure
		os.RemoveAll(path)
		return nil, fmt.Errorf("git clone failed: %w", err)
	}

	return c.buildCloneResult(repo, path, url)
}

// buildAuth creates authentication from AuthConfig
func (c *Client) buildAuth(auth *AuthConfig, url string) (transport.AuthMethod, error) {
	// SSH authentication
	if auth.SSHKeyPath != "" {
		publicKeys, err := ssh.NewPublicKeysFromFile(
			auth.Username,
			auth.SSHKeyPath,
			auth.SSHKeyPass,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to load SSH key: %w", err)
		}
		return publicKeys, nil
	}

	// HTTP(S) authentication
	if auth.Username != "" || auth.Password != "" {
		return &http.BasicAuth{
			Username: auth.Username,
			Password: auth.Password,
		}, nil
	}

	return nil, nil
}

// Pull updates an existing repository
func (c *Client) Pull(path string, opts CloneOptions) error {
	repo, err := git.PlainOpen(path)
	if err != nil {
		return fmt.Errorf("failed to open repository: %w", err)
	}

	worktree, err := repo.Worktree()
	if err != nil {
		return fmt.Errorf("failed to get worktree: %w", err)
	}

	pullOpts := &git.PullOptions{}

	// Setup authentication
	if opts.Auth != nil {
		auth, err := c.buildAuth(opts.Auth, "")
		if err != nil {
			return fmt.Errorf("failed to setup authentication: %w", err)
		}
		pullOpts.Auth = auth
	}

	// Setup progress
	if opts.Progress && c.verbose {
		pullOpts.Progress = os.Stdout
	}

	if c.verbose {
		fmt.Printf("Pulling latest changes for %s...\n", path)
	}

	err = worktree.Pull(pullOpts)
	if err != nil {
		if err == git.NoErrAlreadyUpToDate {
			if c.verbose {
				fmt.Println("Already up to date")
			}
			return nil
		}
		return fmt.Errorf("pull failed: %w", err)
	}

	return nil
}

// Checkout switches to a different branch or commit
func (c *Client) Checkout(path, ref string) error {
	repo, err := git.PlainOpen(path)
	if err != nil {
		return fmt.Errorf("failed to open repository: %w", err)
	}

	worktree, err := repo.Worktree()
	if err != nil {
		return fmt.Errorf("failed to get worktree: %w", err)
	}

	// Parse reference
	hash := plumbing.NewHash(ref)

	checkoutOpts := &git.CheckoutOptions{
		Hash: hash,
	}

	// Try as branch name if not a valid hash
	if hash.IsZero() {
		checkoutOpts.Branch = plumbing.NewBranchReferenceName(ref)
		checkoutOpts.Hash = plumbing.ZeroHash
	}

	if c.verbose {
		fmt.Printf("Checking out %s...\n", ref)
	}

	err = worktree.Checkout(checkoutOpts)
	if err != nil {
		return fmt.Errorf("checkout failed: %w", err)
	}

	return nil
}

// GetCommitHistory retrieves commit history
func (c *Client) GetCommitHistory(path string, limit int) ([]*CommitInfo, error) {
	repo, err := git.PlainOpen(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open repository: %w", err)
	}

	// Get HEAD reference
	head, err := repo.Head()
	if err != nil {
		return nil, fmt.Errorf("failed to get HEAD: %w", err)
	}

	// Get commit iterator
	commitIter, err := repo.Log(&git.LogOptions{
		From: head.Hash(),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get log: %w", err)
	}
	defer commitIter.Close()

	// Collect commits
	commits := make([]*CommitInfo, 0)
	count := 0

	err = commitIter.ForEach(func(commit *object.Commit) error {
		if limit > 0 && count >= limit {
			return fmt.Errorf("limit reached") // Stop iteration
		}

		commits = append(commits, &CommitInfo{
			Hash:      commit.Hash.String(),
			ShortHash: commit.Hash.String()[:7],
			Author:    commit.Author.Name,
			Email:     commit.Author.Email,
			Message:   commit.Message,
			Timestamp: commit.Author.When,
		})

		count++
		return nil
	})

	// Ignore "limit reached" error
	if err != nil && err.Error() != "limit reached" {
		return nil, fmt.Errorf("failed to iterate commits: %w", err)
	}

	return commits, nil
}

// Remove deletes a cached repository
func (c *Client) Remove(path string) error {
	if c.verbose {
		fmt.Printf("Removing repository at %s...\n", path)
	}

	return os.RemoveAll(path)
}

// GetDefaultAuth returns auth config from environment variables
func GetDefaultAuth() *AuthConfig {
	auth := &AuthConfig{}

	// Check for GitHub token
	if token := os.Getenv("GITHUB_TOKEN"); token != "" {
		auth.Username = "git"
		auth.Password = token
		return auth
	}

	// Check for GitLab token
	if token := os.Getenv("GITLAB_TOKEN"); token != "" {
		auth.Username = "oauth2"
		auth.Password = token
		return auth
	}

	// Check for generic credentials
	if username := os.Getenv("GIT_USERNAME"); username != "" {
		auth.Username = username
		auth.Password = os.Getenv("GIT_PASSWORD")
		return auth
	}

	// Check for SSH key
	if sshKey := os.Getenv("GIT_SSH_KEY"); sshKey != "" {
		auth.SSHKeyPath = sshKey
		auth.SSHKeyPass = os.Getenv("GIT_SSH_PASS")
		return auth
	}

	// No auth configured
	return nil
}

// CloneWithDefaults clones with reasonable defaults
func (c *Client) CloneWithDefaults(ctx context.Context, url string) (*CloneResult, error) {
	opts := CloneOptions{
		URL:      url,
		Depth:    1, // Shallow clone for speed
		Auth:     GetDefaultAuth(),
		Progress: c.verbose,
		Timeout:  5 * time.Minute,
	}

	return c.CloneOrOpen(ctx, url, opts)
}

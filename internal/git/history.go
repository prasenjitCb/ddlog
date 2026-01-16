package git

import (
	"fmt"
	"strings"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// HistoryAnalyzer analyzes git history for error correlation
type HistoryAnalyzer struct {
	repoPath string
	repo     *git.Repository
}

// FileHistory represents the commit history of a file
type FileHistory struct {
	FilePath     string
	Commits      []*CommitDetail
	TotalCommits int
	LastModified time.Time
}

// CommitDetail contains detailed information about a commit
type CommitDetail struct {
	Hash         string
	ShortHash    string
	Author       string
	Email        string
	Message      string
	Timestamp    time.Time
	FilesChanged []string
	LinesAdded   int
	LinesDeleted int
}

// BlameResult contains blame information for a file
type BlameResult struct {
	FilePath   string
	LineBlames map[int]*LineBlame
}

// LineBlame contains blame info for a single line
type LineBlame struct {
	LineNumber    int
	CommitHash    string
	Author        string
	Timestamp     time.Time
	CommitMessage string
}

// DeploymentInfo represents a deployment/release
type DeploymentInfo struct {
	Tag        string
	CommitHash string
	Timestamp  time.Time
	Version    string
}

// NewHistoryAnalyzer creates a new git history analyzer
func NewHistoryAnalyzer(repoPath string) (*HistoryAnalyzer, error) {
	repo, err := git.PlainOpen(repoPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open git repository: %w", err)
	}

	return &HistoryAnalyzer{
		repoPath: repoPath,
		repo:     repo,
	}, nil
}

// GetFileHistory retrieves the commit history for a specific file
func (h *HistoryAnalyzer) GetFileHistory(filePath string, limit int) (*FileHistory, error) {
	// Get the HEAD reference
	ref, err := h.repo.Head()
	if err != nil {
		return nil, fmt.Errorf("failed to get HEAD: %w", err)
	}

	// Get commit iterator
	commitIter, err := h.repo.Log(&git.LogOptions{
		From:     ref.Hash(),
		FileName: &filePath,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get log: %w", err)
	}
	defer commitIter.Close()

	history := &FileHistory{
		FilePath: filePath,
		Commits:  make([]*CommitDetail, 0),
	}

	// Collect commits
	count := 0
	err = commitIter.ForEach(func(c *object.Commit) error {
		if limit > 0 && count >= limit {
			return fmt.Errorf("limit reached")
		}

		detail := &CommitDetail{
			Hash:      c.Hash.String(),
			ShortHash: c.Hash.String()[:7],
			Author:    c.Author.Name,
			Email:     c.Author.Email,
			Message:   strings.TrimSpace(c.Message),
			Timestamp: c.Author.When,
		}

		// Get file stats for this commit
		if c.NumParents() > 0 {
			parent, err := c.Parent(0)
			if err == nil {
				stats, err := c.Stats()
				if err == nil {
					for _, stat := range stats {
						if stat.Name == filePath {
							detail.LinesAdded = stat.Addition
							detail.LinesDeleted = stat.Deletion
						}
					}
				}

				// Get files changed
				patch, err := parent.Patch(c)
				if err == nil {
					for _, filePatch := range patch.FilePatches() {
						from, to := filePatch.Files()
						if from != nil {
							detail.FilesChanged = append(detail.FilesChanged, from.Path())
						}
						if to != nil && (from == nil || from.Path() != to.Path()) {
							detail.FilesChanged = append(detail.FilesChanged, to.Path())
						}
					}
				}
			}
		}

		history.Commits = append(history.Commits, detail)
		history.TotalCommits++

		if count == 0 {
			history.LastModified = detail.Timestamp
		}

		count++
		return nil
	})

	if err != nil && err.Error() != "limit reached" {
		return nil, fmt.Errorf("failed to iterate commits: %w", err)
	}

	return history, nil
}

// BlameFile returns blame information for a file
func (h *HistoryAnalyzer) BlameFile(filePath string) (*BlameResult, error) {
	// Get the HEAD reference
	ref, err := h.repo.Head()
	if err != nil {
		return nil, fmt.Errorf("failed to get HEAD: %w", err)
	}

	// Get the commit
	commit, err := h.repo.CommitObject(ref.Hash())
	if err != nil {
		return nil, fmt.Errorf("failed to get commit: %w", err)
	}

	// Run blame
	blame, err := git.Blame(commit, filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to run blame: %w", err)
	}

	result := &BlameResult{
		FilePath:   filePath,
		LineBlames: make(map[int]*LineBlame),
	}

	// Convert blame results
	for i, line := range blame.Lines {
		lineNum := i + 1

		// Get commit details
		commitObj, err := h.repo.CommitObject(line.Hash)
		if err != nil {
			continue
		}

		result.LineBlames[lineNum] = &LineBlame{
			LineNumber:    lineNum,
			CommitHash:    line.Hash.String(),
			Author:        line.Author,
			Timestamp:     line.Date,
			CommitMessage: strings.TrimSpace(commitObj.Message),
		}
	}

	return result, nil
}

// GetRecentCommits gets recent commits, optionally filtered by file paths
func (h *HistoryAnalyzer) GetRecentCommits(since time.Time, paths []string) ([]*CommitDetail, error) {
	// Get the HEAD reference
	ref, err := h.repo.Head()
	if err != nil {
		return nil, fmt.Errorf("failed to get HEAD: %w", err)
	}

	// Get commit iterator
	var commitIter object.CommitIter
	if len(paths) > 0 {
		// Filter by paths
		commitIter, err = h.repo.Log(&git.LogOptions{
			From:     ref.Hash(),
			FileName: &paths[0], // Note: go-git only supports single file
		})
	} else {
		commitIter, err = h.repo.Log(&git.LogOptions{
			From: ref.Hash(),
		})
	}

	if err != nil {
		return nil, fmt.Errorf("failed to get log: %w", err)
	}
	defer commitIter.Close()

	commits := make([]*CommitDetail, 0)

	err = commitIter.ForEach(func(c *object.Commit) error {
		// Stop if commit is before our time threshold
		if c.Author.When.Before(since) {
			return fmt.Errorf("time threshold reached")
		}

		detail := &CommitDetail{
			Hash:         c.Hash.String(),
			ShortHash:    c.Hash.String()[:7],
			Author:       c.Author.Name,
			Email:        c.Author.Email,
			Message:      strings.TrimSpace(c.Message),
			Timestamp:    c.Author.When,
			FilesChanged: make([]string, 0),
		}

		// Get file stats
		stats, err := c.Stats()
		if err == nil {
			for _, stat := range stats {
				detail.FilesChanged = append(detail.FilesChanged, stat.Name)
				detail.LinesAdded += stat.Addition
				detail.LinesDeleted += stat.Deletion
			}
		}

		commits = append(commits, detail)
		return nil
	})

	if err != nil && err.Error() != "time threshold reached" {
		return nil, fmt.Errorf("failed to iterate commits: %w", err)
	}

	return commits, nil
}

// FindRecentDeployments finds recent deployments by looking at tags
func (h *HistoryAnalyzer) FindRecentDeployments(since time.Time) ([]*DeploymentInfo, error) {
	// Get all tags
	tags, err := h.repo.Tags()
	if err != nil {
		return nil, fmt.Errorf("failed to get tags: %w", err)
	}
	defer tags.Close()

	deployments := make([]*DeploymentInfo, 0)

	err = tags.ForEach(func(ref *plumbing.Reference) error {
		tagName := ref.Name().Short()

		// Get the tag object or commit
		var commitHash plumbing.Hash
		var timestamp time.Time

		// Try to get annotated tag
		tagObj, err := h.repo.TagObject(ref.Hash())
		if err == nil {
			// Annotated tag
			timestamp = tagObj.Tagger.When
			commit, err := tagObj.Commit()
			if err == nil {
				commitHash = commit.Hash
			}
		} else {
			// Lightweight tag - points directly to commit
			commit, err := h.repo.CommitObject(ref.Hash())
			if err == nil {
				commitHash = commit.Hash
				timestamp = commit.Author.When
			}
		}

		// Only include if after our time threshold
		if timestamp.After(since) {
			deployments = append(deployments, &DeploymentInfo{
				Tag:        tagName,
				CommitHash: commitHash.String(),
				Timestamp:  timestamp,
				Version:    extractVersion(tagName),
			})
		}

		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("failed to iterate tags: %w", err)
	}

	return deployments, nil
}

// CorrelateWithErrorTime finds commits around an error timestamp
func (h *HistoryAnalyzer) CorrelateWithErrorTime(errorTime time.Time, files []string) ([]*CommitDetail, error) {
	// Look at commits in a 24-hour window before the error
	since := errorTime.Add(-24 * time.Hour)

	commits, err := h.GetRecentCommits(since, files)
	if err != nil {
		return nil, err
	}

	// Filter to only commits before the error time
	relevant := make([]*CommitDetail, 0)
	for _, commit := range commits {
		if commit.Timestamp.Before(errorTime) {
			relevant = append(relevant, commit)
		}
	}

	return relevant, nil
}

// GetCommitDiff gets the diff for a specific commit
func (h *HistoryAnalyzer) GetCommitDiff(hash string) (string, error) {
	// Parse hash
	commitHash := plumbing.NewHash(hash)

	// Get commit
	commit, err := h.repo.CommitObject(commitHash)
	if err != nil {
		return "", fmt.Errorf("failed to get commit: %w", err)
	}

	// Get parent
	if commit.NumParents() == 0 {
		return "Initial commit - no diff available", nil
	}

	parent, err := commit.Parent(0)
	if err != nil {
		return "", fmt.Errorf("failed to get parent: %w", err)
	}

	// Get patch
	patch, err := parent.Patch(commit)
	if err != nil {
		return "", fmt.Errorf("failed to get patch: %w", err)
	}

	return patch.String(), nil
}

// Helper functions

func extractVersion(tagName string) string {
	// Extract version from tag name like v1.2.3, release-1.2.3, etc.
	tagName = strings.TrimPrefix(tagName, "v")
	tagName = strings.TrimPrefix(tagName, "release-")
	tagName = strings.TrimPrefix(tagName, "rel-")
	return tagName
}

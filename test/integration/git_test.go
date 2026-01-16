package integration

import (
	"context"
	"os"
	"testing"

	"github.com/yourusername/ddlog/internal/git"
)

func TestGitOperations(t *testing.T) {
	// Create temp cache directory
	tmpCache, err := os.MkdirTemp("", "ddlog-git-cache-*")
	if err != nil {
		t.Fatalf("Failed to create temp cache: %v", err)
	}
	defer os.RemoveAll(tmpCache)

	t.Run("ClientCreation", func(t *testing.T) {
		client, err := git.NewClient(tmpCache, false)
		if err != nil {
			t.Fatalf("Failed to create git client: %v", err)
		}

		if client == nil {
			t.Fatal("Expected non-nil client")
		}
	})

	t.Run("ListCached", func(t *testing.T) {
		client, _ := git.NewClient(tmpCache, false)

		// Initially cache should be empty
		entries, err := client.ListCached()
		if err != nil {
			t.Fatalf("ListCached failed: %v", err)
		}

		if len(entries) != 0 {
			t.Error("Expected empty cache initially")
		}
	})

	t.Run("CleanupEmpty", func(t *testing.T) {
		client, _ := git.NewClient(tmpCache, false)

		// Cleanup with empty cache should work
		removed, err := client.Cleanup(git.CleanupOptions{
			OlderThan: 0,
		})
		if err != nil {
			t.Fatalf("Cleanup failed: %v", err)
		}

		if len(removed) != 0 {
			t.Error("Expected no removals from empty cache")
		}
	})

	t.Run("RemoveNonExistent", func(t *testing.T) {
		client, _ := git.NewClient(tmpCache, false)

		// Removing non-existent path should return error
		err := client.Remove("/nonexistent/path")
		if err == nil {
			t.Error("Expected error when removing non-existent path")
		}
	})
}

func TestGitCloneDefaults(t *testing.T) {
	tmpCache, err := os.MkdirTemp("", "ddlog-clone-*")
	if err != nil {
		t.Fatalf("Failed to create temp cache: %v", err)
	}
	defer os.RemoveAll(tmpCache)

	client, err := git.NewClient(tmpCache, false)
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	// Test CloneWithDefaults with invalid URL
	t.Run("InvalidURL", func(t *testing.T) {
		ctx := context.Background()
		_, err := client.CloneWithDefaults(ctx, "invalid-url")
		if err == nil {
			t.Error("Expected error with invalid URL")
		}
	})

	// Test CloneWithDefaults with non-existent repo
	t.Run("NonExistentRepo", func(t *testing.T) {
		ctx := context.Background()
		_, err := client.CloneWithDefaults(ctx, "https://github.com/nonexistent/repo-12345")
		if err == nil {
			t.Error("Expected error with non-existent repository")
		}
	})
}

func TestGitRepositoryInfo(t *testing.T) {
	tmpCache, err := os.MkdirTemp("", "ddlog-info-*")
	if err != nil {
		t.Fatalf("Failed to create temp cache: %v", err)
	}
	defer os.RemoveAll(tmpCache)

	client, err := git.NewClient(tmpCache, false)
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	// Test GetRepositoryInfo with invalid path
	t.Run("InvalidPath", func(t *testing.T) {
		_, err := client.GetRepositoryInfo("/nonexistent/repo")
		if err == nil {
			t.Error("Expected error with invalid repository path")
		}
	})
}

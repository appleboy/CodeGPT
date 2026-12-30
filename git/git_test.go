package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCanExecuteGitDiff(t *testing.T) {
	// Test in the current directory (which is a git repository)
	t.Run("in git repository", func(t *testing.T) {
		cmd := New()
		ctx := context.Background()

		err := cmd.CanExecuteGitDiff(ctx)
		if err != nil {
			t.Errorf("CanExecuteGitDiff() should succeed in a git repository, got error: %v", err)
		}
	})

	// Test in a non-git directory
	t.Run("not in git repository", func(t *testing.T) {
		// Create a temporary directory
		tmpDir := t.TempDir()

		// Change to the temporary directory
		t.Chdir(tmpDir)

		cmd := New()
		ctx := context.Background()

		err := cmd.CanExecuteGitDiff(ctx)
		if err == nil {
			t.Error("CanExecuteGitDiff() should fail in a non-git directory")
		}

		expectedMsg := "not a git repository"
		if err != nil && err.Error() != expectedMsg {
			t.Logf("Got expected error: %v", err)
		}
	})

	// Test in a git repository subdirectory
	t.Run("in git repository subdirectory", func(t *testing.T) {
		// Create a test subdirectory in the git repository
		tmpDir := filepath.Join(".", "test_subdir")
		if err := os.MkdirAll(tmpDir, 0o755); err != nil {
			t.Fatalf("Failed to create test directory: %v", err)
		}
		defer os.RemoveAll(tmpDir)

		// Change to the subdirectory
		t.Chdir(tmpDir)

		cmd := New()
		ctx := context.Background()

		err := cmd.CanExecuteGitDiff(ctx)
		if err != nil {
			t.Errorf(
				"CanExecuteGitDiff() should succeed in a git repository subdirectory, got error: %v",
				err,
			)
		}
	})
}

func TestDiffFilesAmend(t *testing.T) {
	t.Chdir(t.TempDir())
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.CommandContext(t.Context(), "git", args...).
			CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile("review.txt", []byte(content+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	git("init")
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.com")
	git("config", "commit.gpgsign", "false")
	git("commit", "--allow-empty", "-m", "base")
	write("original")
	git("add", "review.txt")
	git("commit", "-m", "tip")
	write("staged")
	git("add", "review.txt")
	write("unstaged")

	cmd := New(WithEnableAmend(true))
	diff, err := cmd.DiffFiles(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(diff, "+staged\n") || strings.Contains(diff, "unstaged") ||
		strings.Contains(diff, "original") {
		t.Errorf("expected the staged file relative to the parent of HEAD, got:\n%s", diff)
	}

	git("restore", "--staged", "--source=HEAD^", "review.txt")
	if _, err := cmd.DiffFiles(t.Context()); err == nil {
		t.Error("expected no changes when the index matches the parent of HEAD")
	}
}

package toolchain_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/go-jimu/jimu/internal/toolchain"
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestChangedFilesSinceTheMergeBase(t *testing.T) {
	repo := t.TempDir()
	module := filepath.Join(repo, "svc")
	git(t, repo, "init", "-q", "-b", "main")
	write(t, filepath.Join(module, "a.go"), "package a\n")
	write(t, filepath.Join(module, "b.go"), "package a\n")
	write(t, filepath.Join(repo, "README.md"), "root\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "base")
	git(t, repo, "checkout", "-q", "-b", "feature")
	write(t, filepath.Join(module, "a.go"), "package a\n\nconst X = 1\n")
	git(t, repo, "commit", "-q", "-am", "change a")
	write(t, filepath.Join(module, "internal/c.go"), "package internal\n")
	write(t, filepath.Join(repo, "README.md"), "changed outside the module\n")

	got, err := toolchain.Git{}.ChangedFiles(t.Context(), module, "main")
	if err != nil {
		t.Fatalf("ChangedFiles: %v", err)
	}
	slices.Sort(got)
	if want := []string{"a.go", "internal/c.go"}; !slices.Equal(got, want) {
		t.Errorf("ChangedFiles = %q, want %q", got, want)
	}
}

func TestChangedFilesReportsAMissingBase(t *testing.T) {
	repo := t.TempDir()
	git(t, repo, "init", "-q", "-b", "main")
	write(t, filepath.Join(repo, "a.go"), "package a\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "base")
	if _, err := (toolchain.Git{}).ChangedFiles(t.Context(), repo, "origin/nope"); err == nil {
		t.Error("ChangedFiles with an unknown base succeeded, want an error")
	}
}

func TestDefaultBaseFollowsTheGitHubEvent(t *testing.T) {
	tests := []struct {
		baseRef, event, refName, want string
	}{
		{"main", "pull_request", "12/merge", "origin/main"},
		{"", "push", "main", "origin/main"},
		{"", "", "", "origin/HEAD"},
	}
	for _, tt := range tests {
		t.Setenv("GITHUB_BASE_REF", tt.baseRef)
		t.Setenv("GITHUB_EVENT_NAME", tt.event)
		t.Setenv("GITHUB_REF_NAME", tt.refName)
		if got := toolchain.DefaultBase(); got != tt.want {
			t.Errorf("DefaultBase with base ref %q, event %q, ref %q = %q, want %q", tt.baseRef, tt.event, tt.refName, got, tt.want)
		}
	}
}

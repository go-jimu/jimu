package toolchain

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
)

// Git answers questions about the repository a module lives in.
type Git struct{}

// DefaultBase returns the git revision a change is compared against: origin/$GITHUB_BASE_REF in a pull request, origin/$GITHUB_REF_NAME on a push, else origin/HEAD.
func DefaultBase() string {
	if ref := os.Getenv("GITHUB_BASE_REF"); ref != "" {
		return "origin/" + ref
	}
	if ref := os.Getenv("GITHUB_REF_NAME"); ref != "" && os.Getenv("GITHUB_EVENT_NAME") == "push" {
		return "origin/" + ref
	}
	return "origin/HEAD"
}

// ChangedFiles returns the files under dir, relative to it, that differ from the merge-base of base and HEAD, including uncommitted and untracked ones.
func (Git) ChangedFiles(ctx context.Context, dir, base string) ([]string, error) {
	mergeBase, err := capture(ctx, dir, "git", "merge-base", base, "HEAD")
	if err != nil {
		return nil, err
	}
	diff, err := capture(ctx, dir, "git", "diff", "--name-only", "--relative", "--no-renames", strings.TrimSpace(mergeBase), "--", ".")
	if err != nil {
		return nil, err
	}
	untracked, err := capture(ctx, dir, "git", "ls-files", "--others", "--exclude-standard", "--", ".")
	if err != nil {
		return nil, err
	}
	var files []string
	for _, line := range strings.Split(diff+"\n"+untracked, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			files = append(files, line)
		}
	}
	return files, nil
}

// MergeBase returns the commit where HEAD and base diverged.
func (Git) MergeBase(ctx context.Context, dir, base string) (string, error) {
	out, err := capture(ctx, dir, "git", "merge-base", base, "HEAD")
	return strings.TrimSpace(out), err
}

// TopLevel returns the root of the work tree that holds dir.
func (Git) TopLevel(ctx context.Context, dir string) (string, error) {
	out, err := capture(ctx, dir, "git", "rev-parse", "--show-toplevel")
	return strings.TrimSpace(out), err
}

// CommonDir returns the absolute path of the repository's git directory, shared by every work tree.
func (Git) CommonDir(ctx context.Context, dir string) (string, error) {
	out, err := capture(ctx, dir, "git", "rev-parse", "--path-format=absolute", "--git-common-dir")
	return strings.TrimSpace(out), err
}

// Files returns the files under path at revision rev, relative to dir.
func (Git) Files(ctx context.Context, dir, rev, path string) ([]string, error) {
	out, err := capture(ctx, dir, "git", "ls-tree", "-r", "--name-only", rev, "--", path)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			files = append(files, line)
		}
	}
	return files, nil
}

// Changed returns the porcelain status lines of the paths, relative to dir, that differ from HEAD or are untracked.
func (Git) Changed(ctx context.Context, dir string, paths ...string) ([]string, error) {
	if _, err := capture(ctx, dir, "git", "rev-parse", "--is-inside-work-tree"); err != nil {
		if errors.Is(err, ErrMissing) {
			return nil, err
		}
		return nil, fmt.Errorf("%s: %w", dir, ErrNotRepository)
	}
	out, err := capture(ctx, dir, "git", append([]string{"status", "--porcelain", "--untracked-files=all", "--"}, paths...)...)
	if err != nil {
		return nil, err
	}
	var changed []string
	for line := range strings.Lines(out) {
		if line = strings.TrimRight(line, "\n"); line != "" {
			changed = append(changed, line)
		}
	}
	return changed, nil
}

package toolchain

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Git answers questions about the repository a module lives in.
type Git struct{}

// DefaultBase returns the git revision a change is compared against: origin/$GITHUB_BASE_REF in a pull request, else origin/HEAD.
func DefaultBase() string {
	if ref := os.Getenv("GITHUB_BASE_REF"); ref != "" {
		return "origin/" + ref
	}
	return "origin/HEAD"
}

// ChangedFiles returns the files under dir, relative to it, that differ from the merge-base of base and HEAD, including uncommitted and untracked ones.
func (Git) ChangedFiles(ctx context.Context, dir, base string) ([]string, error) {
	mergeBase, err := output(ctx, dir, "git", "merge-base", base, "HEAD")
	if err != nil {
		return nil, err
	}
	diff, err := output(ctx, dir, "git", "diff", "--name-only", "--relative", "--no-renames", strings.TrimSpace(mergeBase), "--", ".")
	if err != nil {
		return nil, err
	}
	untracked, err := output(ctx, dir, "git", "ls-files", "--others", "--exclude-standard", "--", ".")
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
	out, err := output(ctx, dir, "git", "merge-base", base, "HEAD")
	return strings.TrimSpace(out), err
}

// TopLevel returns the root of the work tree that holds dir.
func (Git) TopLevel(ctx context.Context, dir string) (string, error) {
	out, err := output(ctx, dir, "git", "rev-parse", "--show-toplevel")
	return strings.TrimSpace(out), err
}

// CommonDir returns the absolute path of the repository's git directory, shared by every work tree.
func (Git) CommonDir(ctx context.Context, dir string) (string, error) {
	out, err := output(ctx, dir, "git", "rev-parse", "--path-format=absolute", "--git-common-dir")
	return strings.TrimSpace(out), err
}

// Files returns the files under path at revision rev, relative to dir.
func (Git) Files(ctx context.Context, dir, rev, path string) ([]string, error) {
	out, err := output(ctx, dir, "git", "ls-tree", "-r", "--name-only", rev, "--", path)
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

func output(ctx context.Context, dir, name string, args ...string) (string, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("%w: install %s and put it on PATH: %w", ErrMissing, name, err)
	}
	cmd := exec.CommandContext(ctx, path, args...) //nolint:gosec // The command and its arguments are built by this package; only revisions and dir vary.
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s %s in %s: %w\n%s", name, strings.Join(args, " "), dir, err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

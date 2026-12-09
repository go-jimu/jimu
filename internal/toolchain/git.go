package toolchain

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// DefaultBase returns the git revision a change is compared against: origin/$GITHUB_BASE_REF in a pull request, else origin/HEAD.
func DefaultBase() string {
	if ref := os.Getenv("GITHUB_BASE_REF"); ref != "" {
		return "origin/" + ref
	}
	return "origin/HEAD"
}

// ChangedFiles returns the files under dir, relative to it, that differ from the merge-base of base and HEAD, including uncommitted and untracked ones.
func ChangedFiles(ctx context.Context, dir, base string) ([]string, error) {
	mergeBase, err := gitOutput(ctx, dir, "merge-base", base, "HEAD")
	if err != nil {
		return nil, err
	}
	diff, err := gitOutput(ctx, dir, "diff", "--name-only", "--relative", "--no-renames", strings.TrimSpace(mergeBase), "--", ".")
	if err != nil {
		return nil, err
	}
	untracked, err := gitOutput(ctx, dir, "ls-files", "--others", "--exclude-standard", "--", ".")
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

func gitOutput(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

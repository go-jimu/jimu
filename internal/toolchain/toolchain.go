package toolchain

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// ErrMissing reports that a required command is not on PATH.
var ErrMissing = errors.New("command not on PATH")

// ErrNotRepository reports that a directory is outside any git work tree.
var ErrNotRepository = errors.New("not inside a git work tree")

// Go runs the go command in a module directory, outside any go.work.
type Go struct{}

// ModTidy runs go mod tidy in dir.
func (Go) ModTidy(ctx context.Context, dir string) error {
	return run(ctx, dir, "go", "mod", "tidy")
}

// Build runs go build ./... in dir.
func (Go) Build(ctx context.Context, dir string) error {
	return run(ctx, dir, "go", "build", "./...")
}

// BuildPackages runs go build on the given package patterns in dir.
func (Go) BuildPackages(ctx context.Context, dir string, patterns ...string) error {
	return run(ctx, dir, "go", append([]string{"build"}, patterns...)...)
}

// Get runs go get on the given module queries in dir.
func (Go) Get(ctx context.Context, dir string, queries ...string) error {
	return run(ctx, dir, "go", append([]string{"get"}, queries...)...)
}

// Git runs git in a work tree.
type Git struct{}

// Changed returns the porcelain status lines of the paths, relative to dir, that differ from HEAD or are untracked.
func (Git) Changed(ctx context.Context, dir string, paths ...string) ([]string, error) {
	if _, err := output(ctx, dir, "git", "rev-parse", "--is-inside-work-tree"); err != nil {
		if errors.Is(err, ErrMissing) {
			return nil, err
		}
		return nil, fmt.Errorf("%s: %w", dir, ErrNotRepository)
	}
	out, err := output(ctx, dir, "git", append([]string{"status", "--porcelain", "--untracked-files=all", "--"}, paths...)...)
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

// Buf runs buf, which local contracts need.
type Buf struct{}

// Version returns what buf --version prints, such as 1.67.0.
func (Buf) Version(ctx context.Context, dir string) (string, error) {
	out, err := output(ctx, dir, "buf", "--version")
	return strings.TrimSpace(out), err
}

// Generate runs buf generate for the files under path in dir.
func (Buf) Generate(ctx context.Context, dir, path string) error {
	return run(ctx, dir, "buf", "generate", "--path", path)
}

func run(ctx context.Context, dir, name string, args ...string) error {
	_, err := output(ctx, dir, name, args...)
	return err
}

func output(ctx context.Context, dir, name string, args ...string) (string, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("%w: install %s and put it on PATH: %w", ErrMissing, name, err)
	}
	cmd := exec.CommandContext(ctx, path, args...) //nolint:gosec // The command and its arguments are fixed by this package; only dir varies.
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		combined := strings.TrimSpace(stdout.String() + stderr.String())
		return "", fmt.Errorf("%s %s in %s: %w\n%s", name, strings.Join(args, " "), dir, err, combined)
	}
	return stdout.String(), nil
}

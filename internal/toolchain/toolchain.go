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

func run(ctx context.Context, dir, name string, args ...string) error {
	path, err := exec.LookPath(name)
	if err != nil {
		return fmt.Errorf("%w: install %s and put it on PATH: %w", ErrMissing, name, err)
	}
	cmd := exec.CommandContext(ctx, path, args...) //nolint:gosec // The command and its arguments are fixed by this package; only dir varies.
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s in %s: %w\n%s", name, strings.Join(args, " "), dir, err, strings.TrimSpace(output.String()))
	}
	return nil
}

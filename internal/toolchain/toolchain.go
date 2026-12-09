package toolchain

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/go-jimu/jimu/internal/usage"
	"golang.org/x/mod/semver"
)

// ErrMissing reports that a required command is not on PATH.
var ErrMissing = usage.New("command not on PATH")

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

// Buf runs buf, which local contracts need.
type Buf struct{}

// Version returns what buf --version prints, such as 1.67.0.
func (Buf) Version(ctx context.Context, dir string) (string, error) {
	out, err := capture(ctx, dir, "buf", "--version")
	return strings.TrimSpace(out), err
}

// Generate runs buf generate for the files under path in dir.
func (Buf) Generate(ctx context.Context, dir, path string) error {
	return run(ctx, dir, "buf", "generate", "--path", path)
}

// ErrOutdated reports a command older than the version the service pins.
var ErrOutdated = usage.New("command older than the pinned version")

// BufVersioner reports the version of buf on PATH.
type BufVersioner interface {
	Version(ctx context.Context, dir string) (string, error)
}

// RequireBuf checks that buf reports want or newer; a missing or older buf is an ErrMissing or ErrOutdated error naming the install command.
func RequireBuf(ctx context.Context, buf BufVersioner, dir, want string) error {
	install := "go install github.com/bufbuild/buf/cmd/buf@" + want + " (make tools)"
	got, err := buf.Version(ctx, dir)
	if errors.Is(err, ErrMissing) {
		return &bufError{fmt.Sprintf("buf %s or newer is missing from PATH; install it with %s", want, install), ErrMissing}
	}
	if err != nil {
		return err
	}
	if version := "v" + strings.TrimPrefix(got, "v"); !semver.IsValid(version) || semver.Compare(version, want) < 0 {
		return &bufError{fmt.Sprintf("buf %s is older than BUF_VERSION %s; install it with %s", got, want, install), ErrOutdated}
	}
	return nil
}

type bufError struct {
	msg  string
	kind error
}

func (e *bufError) Error() string { return e.msg }
func (e *bufError) Unwrap() error { return e.kind }

func run(ctx context.Context, dir, name string, args ...string) error {
	_, err := capture(ctx, dir, name, args...)
	return err
}

func capture(ctx context.Context, dir, name string, args ...string) (string, error) {
	stdout, stderr, err := execute(ctx, dir, name, args...)
	if err != nil {
		return "", failed(dir, name, args, stdout, stderr, err)
	}
	return stdout, nil
}

func execute(ctx context.Context, dir, name string, args ...string) (string, string, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		return "", "", fmt.Errorf("%w: install %s and put it on PATH: %w", ErrMissing, name, err)
	}
	cmd := exec.CommandContext(ctx, path, args...) //nolint:gosec // The command and its arguments are fixed by this package; only dir varies.
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	return stdout.String(), stderr.String(), err
}

func failed(dir, name string, args []string, stdout, stderr string, err error) error {
	if errors.Is(err, ErrMissing) {
		return err
	}
	return fmt.Errorf("%s %s in %s: %w\n%s", name, strings.Join(args, " "), dir, err, strings.TrimSpace(stdout+stderr))
}

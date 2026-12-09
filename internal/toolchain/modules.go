package toolchain

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// Module is a module as go list -m -json reports it.
type Module struct {
	Path       string
	Version    string
	Main       bool
	Replace    *Module
	Update     *Module
	Retracted  []string
	Deprecated string
}

// Env returns the value of a go environment variable as the go command sees it in dir.
func (Go) Env(ctx context.Context, dir, name string) (string, error) {
	out, err := goOutput(ctx, dir, "env", name)
	return strings.TrimSpace(out), err
}

// Modules lists the active modules matching patterns in dir; with query it also asks the module proxy for updates, retractions and deprecations.
func (Go) Modules(ctx context.Context, dir string, query bool, patterns ...string) ([]Module, error) {
	args := []string{"list", "-m", "-json", "-mod=readonly"}
	if query {
		args = append(args, "-u", "-retracted")
	}
	out, err := goOutput(ctx, dir, append(args, patterns...)...)
	if err != nil {
		return nil, err
	}
	var mods []Module
	dec := json.NewDecoder(strings.NewReader(out))
	for {
		var m Module
		if err := dec.Decode(&m); errors.Is(err, io.EOF) {
			return mods, nil
		} else if err != nil {
			return nil, fmt.Errorf("go %s in %s: decode output: %w", strings.Join(args, " "), dir, err)
		}
		mods = append(mods, m)
	}
}

func goOutput(ctx context.Context, dir string, args ...string) (string, error) {
	path, err := exec.LookPath("go")
	if err != nil {
		return "", fmt.Errorf("%w: install go and put it on PATH: %w", ErrMissing, err)
	}
	cmd := exec.CommandContext(ctx, path, args...) //nolint:gosec // The arguments are built by this package; only patterns and dir vary.
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("go %s in %s: %w\n%s", strings.Join(args, " "), dir, err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

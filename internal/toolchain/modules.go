package toolchain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	out, err := capture(ctx, dir, "go", "env", name)
	return strings.TrimSpace(out), err
}

// Modules lists the active modules matching patterns in dir; with query it also asks the module proxy for updates, retractions and deprecations.
func (Go) Modules(ctx context.Context, dir string, query bool, patterns ...string) ([]Module, error) {
	args := []string{"list", "-m", "-json", "-mod=readonly"}
	if query {
		args = append(args, "-u", "-retracted")
	}
	out, err := capture(ctx, dir, "go", append(args, patterns...)...)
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

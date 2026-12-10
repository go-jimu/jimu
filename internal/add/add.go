package add

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/go-jimu/jimu/internal/contract"
	"github.com/go-jimu/jimu/internal/plan"
	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/skeleton"
	"github.com/go-jimu/jimu/internal/toolchain"
	"github.com/go-jimu/jimu/internal/usage"
)

// requirement is a module add requires, at the version it pins when the service has none.
type requirement struct{ path, version string }

// requires are the modules the context imports beyond the base skeleton's go.mod.
var requires = []requirement{
	{"github.com/go-playground/validator/v10", "v10.30.3"},
	{"github.com/google/uuid", "v1.6.0"},
}

// Request is one run of add.
type Request struct {
	// Dir is the service's module root.
	Dir       string
	Name      string
	Aggregate string
	// Contract is the import path of an external contract; empty writes a local proto.
	Contract string
	Service  string
	Cmd      string
	DB       string
}

// Git reports uncommitted changes.
type Git interface {
	Changed(ctx context.Context, dir string, paths ...string) ([]string, error)
}

// Buf generates local contracts.
type Buf interface {
	Version(ctx context.Context, dir string) (string, error)
	Generate(ctx context.Context, dir, path string) error
}

// Go adds requirements and builds packages.
type Go interface {
	Get(ctx context.Context, dir string, queries ...string) error
	BuildPackages(ctx context.Context, dir string, patterns ...string) error
}

// Tools are the external commands add runs.
type Tools struct {
	Git      Git
	Buf      Buf
	Go       Go
	Contract func(context.Context, contract.Request) (contract.Contract, error)
}

// Context is a planned bounded context: every file change, then the commands that complete and verify it.
type Context struct {
	Dir  string
	Name string
	Plan plan.Plan
	// Generate is the proto directory buf generates, empty for an external contract.
	Generate string
	// Get are the go get queries that require the context's imports.
	Get []string
	// Build are the packages built to verify the context.
	Build []string
	// Fill are the places where the context's business is written next.
	Fill []string
}

// Modified returns the existing files a run changes.
func (c Context) Modified() []string {
	var files []string
	for _, e := range c.Plan.Edits {
		files = append(files, e.Path)
	}
	if len(c.Get) > 0 {
		files = append(files, c.Plan.Preserve...)
	}
	return files
}

// Write applies c, generates and builds it, and restores the service byte for byte when any step fails.
func Write(ctx context.Context, c Context, tools Tools) error {
	return write(c.Dir, c.Plan, func() error { return c.complete(ctx, tools) })
}

func write(dir string, p plan.Plan, complete func() error) error {
	applied, err := p.Apply(dir)
	if err != nil {
		return err
	}
	if err = complete(); err == nil {
		return nil
	}
	if rollbackErr := applied.Rollback(); rollbackErr != nil {
		return errors.Join(err, fmt.Errorf("restore the service with git checkout and git clean: %w", rollbackErr))
	}
	return fmt.Errorf("%w\nadd removed the files it created and restored the files it changed", err)
}

func (c Context) complete(ctx context.Context, tools Tools) error {
	if c.Generate != "" {
		if err := tools.Buf.Generate(ctx, c.Dir, c.Generate); err != nil {
			return err
		}
	}
	if len(c.Get) > 0 {
		if err := tools.Go.Get(ctx, c.Dir, c.Get...); err != nil {
			return err
		}
	}
	return tools.Go.BuildPackages(ctx, c.Dir, c.Build...)
}

// Next returns the commands that follow a successful add.
func Next() []string {
	return []string{"make verify"}
}

func checkClean(ctx context.Context, dir string, git Git, paths []string) error {
	changed, err := git.Changed(ctx, dir, paths...)
	if errors.Is(err, toolchain.ErrNotRepository) {
		return usage.Wrap(errors.New("the service is not in a git work tree; add edits committed files so git can restore an interrupted run, so run git init and commit the service first"))
	}
	if err != nil {
		return err
	}
	if len(changed) > 0 {
		return usage.Wrap(fmt.Errorf("add edits %s, which have uncommitted changes:\n  %s\ncommit or stash them first, so git can restore an interrupted run", strings.Join(paths, ", "), strings.Join(changed, "\n  ")))
	}
	return nil
}

func checkBufGen(dir, name string) error {
	data, err := os.ReadFile(filepath.Join(dir, "buf.gen.yaml")) //nolint:gosec // The service's own buf.gen.yaml.
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var gen struct {
		Clean bool `yaml:"clean"`
	}
	if err := yaml.Unmarshal(data, &gen); err != nil {
		return usage.Wrap(fmt.Errorf("buf.gen.yaml: %w", err))
	}
	if gen.Clean {
		return usage.Wrap(fmt.Errorf("buf.gen.yaml sets clean: true, so buf generate --path proto/%s would delete the code generated for every other contract, which add cannot restore; remove clean: true, since add generates one contract at a time and make generate regenerates them all", name))
	}
	return nil
}

func checkBuf(ctx context.Context, dir string, buf Buf) error {
	pinned, err := project.ReadBufVersion(dir)
	if err != nil {
		return err
	}
	want, err := skeleton.BufVersion(pinned)
	if err != nil {
		return err
	}
	err = toolchain.RequireBuf(ctx, buf, dir, want)
	switch {
	case errors.Is(err, toolchain.ErrMissing):
		return usage.Wrap(fmt.Errorf("a local contract needs buf: %w; or bind an external contract with --contract", err))
	case errors.Is(err, toolchain.ErrOutdated):
		return usage.Wrap(err)
	}
	return err
}

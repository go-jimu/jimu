package add

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/go-jimu/jimu/internal/contract"
	"github.com/go-jimu/jimu/internal/plan"
	"github.com/go-jimu/jimu/internal/toolchain"
	"golang.org/x/mod/semver"
)

// ErrUsage marks a request add cannot carry out as given; the error names the change that lets it run.
var ErrUsage = errors.New("usage error")

// requires are the modules the context imports beyond the base skeleton's go.mod, at the version add pins when the service has none.
var requires = []struct{ path, version string }{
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
	applied, err := c.Plan.Apply(c.Dir)
	if err != nil {
		return err
	}
	if err = c.complete(ctx, tools); err == nil {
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
		return usage(errors.New("the service is not in a git work tree; add edits committed files so git can restore an interrupted run, so run git init and commit the service first"))
	}
	if err != nil {
		return err
	}
	if len(changed) > 0 {
		return usage(fmt.Errorf("add edits %s, which have uncommitted changes:\n  %s\ncommit or stash them first, so git can restore an interrupted run", strings.Join(paths, ", "), strings.Join(changed, "\n  ")))
	}
	return nil
}

func checkBuf(ctx context.Context, dir string, buf Buf) error {
	want, err := bufVersion(dir)
	if err != nil {
		return err
	}
	install := fmt.Sprintf("make tools (go install github.com/bufbuild/buf/cmd/buf@%s)", want)
	got, err := buf.Version(ctx, dir)
	if errors.Is(err, toolchain.ErrMissing) {
		return usage(fmt.Errorf("a local contract needs buf %s or newer on PATH; install it with %s, or bind an external contract with --contract", want, install))
	}
	if err != nil {
		return err
	}
	if version := "v" + strings.TrimPrefix(got, "v"); !semver.IsValid(version) || semver.Compare(version, want) < 0 {
		return usage(fmt.Errorf("buf %s is older than BUF_VERSION %s; install %s with %s", got, want, want, install))
	}
	return nil
}

type usageError struct{ err error }

func (e usageError) Error() string        { return e.err.Error() }
func (e usageError) Unwrap() error        { return e.err }
func (e usageError) Is(target error) bool { return target == ErrUsage }

func usage(err error) error { return usageError{err} }

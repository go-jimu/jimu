package create

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"

	"github.com/go-jimu/jimu/internal/plan"
	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/render"
	"github.com/go-jimu/jimu/internal/skeleton"
	"github.com/go-jimu/jimu/internal/usage"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

const replacedVersion = "v0.0.0-00010101000000-000000000000"

var owner = regexp.MustCompile(`^@[A-Za-z0-9](?:[A-Za-z0-9-]{0,37}[A-Za-z0-9])?(?:/[A-Za-z0-9](?:[A-Za-z0-9_.-]*[A-Za-z0-9])?)?$`)

// Jimu is how the service's go.mod requires jimu: a released Version, or a local Replace directory for jimu's own tests.
type Jimu struct {
	Version string
	Replace string
}

// Request is one run of new.
type Request struct {
	Module       string
	Dir          string
	Capabilities []string
	// Database is the database the service runs on, a name of project.Databases; empty is the first, MySQL.
	Database string
	Jimu     Jimu
	// Owner is the GitHub team (@org/team) or user (@user) CODEOWNERS names; empty writes no CODEOWNERS.
	Owner string
}

// Data is what skeleton templates see.
type Data struct {
	Module string
	Name   string
	Jimu   Jimu
	Owner  string
}

// Go is the subset of the go command new runs after writing.
type Go interface {
	ModTidy(ctx context.Context, dir string) error
	Build(ctx context.Context, dir string) error
}

// Service is a planned service: its module, its directory, its database, its resolved capabilities and every file to write there.
type Service struct {
	Module       string
	Dir          string
	Database     project.Database
	Capabilities []string
	Plan         plan.Plan
}

// Plan validates req and renders the base and the chosen capabilities into a Plan without writing anything.
func Plan(req Request) (Service, error) {
	if err := module.CheckPath(req.Module); err != nil {
		return Service{}, usage.Wrap(fmt.Errorf("%w; pass a module path such as github.com/acme/order", err))
	}
	capabilities, err := skeleton.Resolve(req.Capabilities)
	if err != nil {
		return Service{}, usage.Wrap(err)
	}
	database, err := skeleton.Database(req.Database)
	if err != nil {
		return Service{}, usage.Wrap(err)
	}
	if req.Owner != "" && !owner.MatchString(req.Owner) {
		return Service{}, usage.Wrap(fmt.Errorf("--owner %q names no GitHub team or user; pass @org/team or @user, who must approve changes to the lint exemptions, the Makefile, CI and the schema", req.Owner))
	}
	jimu, err := pin(req.Jimu)
	if err != nil {
		return Service{}, err
	}
	name := skeleton.ServiceName(req.Module)
	dir := req.Dir
	if dir == "" {
		dir = name
	}
	if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
		return Service{}, usage.Wrap(fmt.Errorf("%s exists; new writes into a new directory, so pass --dir with a free path", dir))
	}
	layers := skeleton.Layers(capabilities)
	if req.Owner != "" {
		layers = append(layers, skeleton.CodeOwners)
	}
	files, err := render.Render(skeleton.FS, layers, string(database), Data{Module: req.Module, Name: name, Jimu: jimu, Owner: req.Owner})
	if err != nil {
		return Service{}, err
	}
	p := plan.Plan{Files: make([]plan.File, len(files))}
	for i, f := range files {
		p.Files[i] = plan.File{Path: f.Path, Data: f.Data}
	}
	return Service{Module: req.Module, Dir: dir, Database: database, Capabilities: capabilities, Plan: p}, nil
}

// Write writes s, runs go mod tidy and go build, and removes the directory again when any step fails.
func Write(ctx context.Context, s Service, gotool Go) error {
	applied, err := s.Plan.Apply(s.Dir)
	if err != nil {
		return err
	}
	err = gotool.ModTidy(ctx, s.Dir)
	if err == nil {
		err = gotool.Build(ctx, s.Dir)
	}
	if err != nil {
		if rollbackErr := applied.Rollback(); rollbackErr != nil {
			return errors.Join(err, fmt.Errorf("remove %s by hand: %w", s.Dir, rollbackErr))
		}
		return fmt.Errorf("%w\n%s was removed", err, s.Dir)
	}
	return nil
}

// Next returns the commands that follow a successful new in dir.
func Next(dir string) []string {
	return []string{"cd " + dir, "go tool jimu explain workflow"}
}

func pin(jimu Jimu) (Jimu, error) {
	if jimu.Replace != "" {
		if jimu.Version == "" {
			jimu.Version = replacedVersion
		}
		return jimu, nil
	}
	if !semver.IsValid(jimu.Version) || semver.Build(jimu.Version) != "" {
		return Jimu{}, usage.Wrap(errors.New("new pins the running jimu's version in go.mod, so run a released jimu: go run github.com/go-jimu/jimu@latest new <module>"))
	}
	return jimu, nil
}

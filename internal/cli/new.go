package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/go-jimu/jimu/internal/create"
	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/skeleton"
	"github.com/go-jimu/jimu/internal/usage"
)

const newUsage = "Usage: jimu new [--database <mysql|postgresql>] [--with <capability>,...] [--owner @org/team] [--dir <path>] [--dry-run] [--json] <module>"

type newResult struct {
	Module       string   `json:"module"`
	Dir          string   `json:"dir"`
	Database     string   `json:"database"`
	Capabilities []string `json:"capabilities"`
	DryRun       bool     `json:"dry_run"`
	Files        []string `json:"files"`
	Next         []string `json:"next,omitempty"`
}

func runNew(env Env, args []string) int {
	flags := flag.NewFlagSet("new", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	dir := flags.String("dir", "", "directory to create; defaults to the module path's last element")
	database := flags.String("database", string(project.Databases[0]), "the database the service runs on: "+strings.Join(databaseNames(), ", "))
	with := flags.String("with", "", "comma-separated capabilities: "+strings.Join(skeleton.Names(), ", "))
	owner := flags.String("owner", "", "GitHub team (@org/team) or user (@user) that .github/CODEOWNERS names for the gates")
	dryRun := flags.Bool("dry-run", false, "list the files without writing them")
	asJSON := flags.Bool("json", false, "print the result and diagnostics as JSON")
	positional, err := parseInterspersed(flags, args)
	if err == nil && len(positional) != 1 {
		err = errors.New("pass exactly one module path")
	}
	if err != nil {
		return report(env, "new", *asJSON, ExitUsage, fmt.Errorf("%w\n%s", err, newUsage))
	}

	service, err := create.Plan(create.Request{Module: positional[0], Dir: *dir, Capabilities: splitList(*with), Database: *database, Jimu: env.Jimu, Owner: *owner})
	if err != nil {
		return report(env, "new", *asJSON, exitCode(err), err)
	}
	result := newResult{
		Module:       service.Module,
		Dir:          service.Dir,
		Database:     string(service.Database),
		Capabilities: service.Capabilities,
		DryRun:       *dryRun,
		Files:        service.Plan.Paths(),
	}
	if !*dryRun {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := create.Write(ctx, service, env.Go); err != nil {
			return report(env, "new", *asJSON, exitCode(err), err)
		}
		result.Next = create.Next(service.Dir)
	}
	writeNewResult(env.Stdout, *asJSON, result)
	return ExitOK
}

func writeNewResult(w io.Writer, asJSON bool, r newResult) {
	if asJSON {
		_ = newEncoder(w).Encode(r)
		return
	}
	verb := "Created"
	if r.DryRun {
		verb = "Would create"
	}
	with := "no capabilities"
	if len(r.Capabilities) > 0 {
		with = strings.Join(r.Capabilities, ", ")
	}
	fmt.Fprintf(w, "%s %s in %s on %s with %s:\n", verb, r.Module, r.Dir, project.Database(r.Database).Title(), with)
	for _, f := range r.Files {
		fmt.Fprintf(w, "  %s\n", f)
	}
	if len(r.Next) > 0 {
		fmt.Fprintln(w, "Next:")
		for _, n := range r.Next {
			fmt.Fprintf(w, "  %s\n", n)
		}
	}
}

func databaseNames() []string {
	names := make([]string, len(project.Databases))
	for i, d := range project.Databases {
		names[i] = string(d)
	}
	return names
}

func splitList(list string) []string {
	var items []string
	for item := range strings.SplitSeq(list, ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}

func parseInterspersed(flags *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for {
		if err := flags.Parse(args); err != nil {
			return nil, err
		}
		args = flags.Args()
		if len(args) == 0 {
			return positional, nil
		}
		positional = append(positional, args[0])
		args = args[1:]
	}
}

func exitCode(err error) int {
	if errors.Is(err, usage.ErrUsage) {
		return ExitUsage
	}
	return ExitFailure
}

func report(env Env, command string, asJSON bool, code int, err error) int {
	if asJSON {
		_ = newEncoder(env.Stderr).Encode(struct {
			Error string `json:"error"`
			Code  int    `json:"code"`
		}{err.Error(), code})
		return code
	}
	fmt.Fprintf(env.Stderr, "jimu %s: %v\n", command, err)
	return code
}

func newEncoder(w io.Writer) *json.Encoder {
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	return encoder
}

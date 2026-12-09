package cli

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/go-jimu/jimu/internal/add"
)

const addUsage = "Usage: jimu add [--aggregate <Name>] [--contract <import path> [--service <Service>]] [--cmd <entry>] [--db <database>] [--dry-run] [--json] <name>"

type addResult struct {
	Name     string   `json:"name"`
	DryRun   bool     `json:"dry_run"`
	Created  []string `json:"created"`
	Modified []string `json:"modified"`
	Commands []string `json:"commands"`
	Fill     []string `json:"fill,omitempty"`
	Next     []string `json:"next,omitempty"`
}

func runAdd(env Env, args []string) int {
	flags := flag.NewFlagSet("add", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	req := add.Request{Dir: cmp.Or(env.Dir, ".")}
	flags.StringVar(&req.Aggregate, "aggregate", "", "the Aggregate's name; defaults to the context name with an upper-case first letter")
	flags.StringVar(&req.Contract, "contract", "", "import path of a generated contract in a required IDL module; omitted, add writes a local proto")
	flags.StringVar(&req.Service, "service", "", "the service of --contract when its package has several")
	flags.StringVar(&req.Cmd, "cmd", "", "the entry under cmd/ that runs the context; needed when there are several")
	flags.StringVar(&req.DB, "db", "", "the database under migrations/ that holds the table; needed when there are several")
	dryRun := flags.Bool("dry-run", false, "list the changes without making them")
	asJSON := flags.Bool("json", false, "print the result and diagnostics as JSON")
	positional, err := parseInterspersed(flags, args)
	if err == nil && len(positional) != 1 {
		err = errors.New("pass exactly one context name")
	}
	if err == nil && req.Service != "" && req.Contract == "" {
		err = errors.New("--service picks a service of --contract; pass --contract too")
	}
	if err != nil {
		return report(env, "add", *asJSON, ExitUsage, fmt.Errorf("%w\n%s", err, addUsage))
	}
	req.Name = positional[0]

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	planned, err := add.Plan(ctx, req, env.Tools)
	if err != nil {
		return report(env, "add", *asJSON, exitCode(err), err)
	}
	result := addResultOf(planned, *dryRun)
	if !*dryRun {
		if err := add.Write(ctx, planned, env.Tools); err != nil {
			return report(env, "add", *asJSON, exitCode(err), err)
		}
		result.Fill = planned.Fill
		result.Next = add.Next()
	}
	writeAddResult(env.Stdout, *asJSON, result)
	return ExitOK
}

func addResultOf(c add.Context, dryRun bool) addResult {
	r := addResult{Name: c.Name, DryRun: dryRun, Created: c.Plan.Paths(), Modified: c.Modified()}
	for _, dir := range c.Plan.Dirs {
		r.Created = append(r.Created, dir+"/")
	}
	if c.Generate != "" {
		r.Commands = append(r.Commands, "buf generate --path "+c.Generate)
	}
	if len(c.Get) > 0 {
		r.Commands = append(r.Commands, "go get "+strings.Join(c.Get, " "))
	}
	r.Commands = append(r.Commands, "go build "+strings.Join(c.Build, " "))
	return r
}

func writeAddResult(w io.Writer, asJSON bool, r addResult) {
	if asJSON {
		_ = newEncoder(w).Encode(r)
		return
	}
	verb := "Added"
	if r.DryRun {
		verb = "Would add"
	}
	fmt.Fprintf(w, "%s the %s context.\n", verb, r.Name)
	for _, section := range []struct {
		title string
		lines []string
	}{
		{"Create", r.Created},
		{"Modify", r.Modified},
		{"Run", r.Commands},
		{"Fill in", r.Fill},
		{"Next", r.Next},
	} {
		if len(section.lines) == 0 {
			continue
		}
		fmt.Fprintf(w, "%s:\n", section.title)
		for _, line := range section.lines {
			fmt.Fprintf(w, "  %s\n", line)
		}
	}
}

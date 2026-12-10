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

type capabilityResult struct {
	Capability string `json:"capability"`
	Context    string `json:"context,omitempty"`
	DryRun     bool   `json:"dry_run"`
	// Added lists the capabilities the run adds; empty when the service has them.
	Added    []string `json:"added"`
	Created  []string `json:"created"`
	Modified []string `json:"modified"`
	Commands []string `json:"commands"`
	Fill     []string `json:"fill,omitempty"`
	// Guide is how Context uses the capability, as Markdown.
	Guide string   `json:"guide,omitempty"`
	Next  []string `json:"next,omitempty"`
}

func runAddCapability(env Env, args []string) int {
	flags := flag.NewFlagSet("add capability", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	req := add.CapabilityRequest{Dir: cmp.Or(env.Dir, ".")}
	flags.StringVar(&req.Context, "context", "", "the bounded context to print the capability's guide for")
	flags.StringVar(&req.Cmd, "cmd", "", "the entry under cmd/ that runs the capability; needed when there are several")
	flags.StringVar(&req.DB, "db", "", "the database under migrations/ that holds the capability's tables; needed when there are several")
	dryRun := flags.Bool("dry-run", false, "list the changes without making them")
	asJSON := flags.Bool("json", false, "print the result and diagnostics as JSON")
	positional, err := parseInterspersed(flags, args)
	if err == nil && len(positional) != 1 {
		err = errors.New("pass exactly one capability")
	}
	if err != nil {
		return report(env, "add", *asJSON, ExitUsage, fmt.Errorf("%w\n%s", err, addCapabilityUsage))
	}
	req.Capability = positional[0]

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	planned, err := add.PlanCapability(ctx, req, env.Tools)
	if err != nil {
		return report(env, "add", *asJSON, exitCode(err), err)
	}
	result := capabilityResultOf(planned, *dryRun)
	if !*dryRun {
		if err := add.WriteCapability(ctx, planned, env.Tools); err != nil {
			return report(env, "add", *asJSON, exitCode(err), err)
		}
		result.Fill = planned.Fill
		result.Next = planned.Next()
	}
	writeCapabilityResult(env.Stdout, *asJSON, result)
	return ExitOK
}

func capabilityResultOf(c add.Capability, dryRun bool) capabilityResult {
	r := capabilityResult{
		Capability: c.Name, Context: c.Context, DryRun: dryRun, Guide: c.Guide,
		Added: c.Added, Created: c.Plan.Paths(), Modified: c.Modified(),
	}
	if len(c.Get) > 0 {
		r.Commands = append(r.Commands, "go get "+strings.Join(c.Get, " "))
	}
	if len(c.Build) > 0 {
		r.Commands = append(r.Commands, "go build "+strings.Join(c.Build, " "))
	}
	return r
}

func writeCapabilityResult(w io.Writer, asJSON bool, r capabilityResult) {
	if asJSON {
		for _, list := range []*[]string{&r.Added, &r.Created, &r.Modified, &r.Commands} {
			if *list == nil {
				*list = []string{}
			}
		}
		_ = newEncoder(w).Encode(r)
		return
	}
	switch {
	case len(r.Added) == 0:
		fmt.Fprintf(w, "The service has %s; nothing to add.\n", r.Capability)
	case r.DryRun:
		fmt.Fprintf(w, "Would add %s to the service.\n", strings.Join(r.Added, " and "))
	default:
		fmt.Fprintf(w, "Added %s to the service.\n", strings.Join(r.Added, " and "))
	}
	writeSections(w, []section{
		{"Create", r.Created},
		{"Modify", r.Modified},
		{"Run", r.Commands},
		{"Fill in", r.Fill},
		{"Next", r.Next},
	})
	if r.Guide != "" {
		fmt.Fprintf(w, "\n%s", r.Guide)
	}
}

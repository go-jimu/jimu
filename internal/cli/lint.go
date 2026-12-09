package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/go-jimu/jimu/internal/lint"
	"github.com/go-jimu/jimu/internal/rules"
	"github.com/go-jimu/jimu/internal/toolchain"
)

const lintUsage = "Usage: jimu lint [--rules <id|group/*>,...] [--base <rev>] [--fix] [--json] [packages]; ./... (the default) from the module root is a full run"

func runLint(env Env, args []string) int {
	flags := flag.NewFlagSet("lint", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	asJSON := flags.Bool("json", false, "print the result as one JSON object")
	selector := flags.String("rules", "", "comma-separated rule IDs or group/* patterns to run; every rule by default")
	fix := flags.Bool("fix", false, "apply the fixes rules mark safe, then lint again and report what remains")
	base := flags.String("base", "", "git revision a change is compared against for exemption expiry and contract/breaking; origin/$GITHUB_BASE_REF, else origin/HEAD, by default")
	patterns, err := parseInterspersed(flags, args)
	if err != nil {
		return report(env, "lint", *asJSON, ExitUsage, fmt.Errorf("%w\n%s", err, lintUsage))
	}
	selected, unknown := rules.Select(*selector)
	if len(unknown) > 0 {
		return report(env, "lint", *asJSON, ExitUsage, fmt.Errorf("--rules %q matches no rule; go tool jimu explain lists the rule IDs and groups", strings.Join(unknown, ",")))
	}
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	dir, err := os.Getwd()
	if err != nil {
		return report(env, "lint", *asJSON, ExitUsage, err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	changes, err := changedFiles(ctx, dir, *base)
	if err != nil {
		return report(env, "lint", *asJSON, ExitUsage, fmt.Errorf("--base %s: %w", *base, err))
	}
	if *base == "" {
		*base = toolchain.DefaultBase()
	}
	res, err := lint.Run(ctx, lint.Config{Dir: dir, Patterns: patterns, Rules: selected, Changes: changes, Base: *base, Fix: *fix})
	if err != nil {
		return report(env, "lint", *asJSON, ExitUsage, err)
	}
	writeNotes(env.Stderr, res, *asJSON)
	if *asJSON {
		if err := lint.WriteJSON(env.Stdout, res); err != nil {
			return report(env, "lint", true, ExitUsage, err)
		}
	} else {
		lint.WriteText(env.Stdout, res)
	}
	if res.Failed() {
		return ExitFailure
	}
	return ExitOK
}

func changedFiles(ctx context.Context, dir, base string) (*lint.Changes, error) {
	explicit := base != ""
	if !explicit {
		base = toolchain.DefaultBase()
	}
	files, err := toolchain.Git{}.ChangedFiles(ctx, dir, base)
	if err != nil {
		if explicit || errors.Is(err, context.Canceled) {
			return nil, err
		}
		return nil, nil
	}
	return &lint.Changes{Files: files}, nil
}

func writeNotes(stderr io.Writer, res *lint.Result, asJSON bool) {
	for _, e := range res.LoadErrors {
		writeNote(stderr, asJSON, "error", e)
	}
	for _, w := range res.Warnings {
		writeNote(stderr, asJSON, "warning", w)
	}
}

func writeNote(stderr io.Writer, asJSON bool, level, message string) {
	if asJSON {
		_ = newEncoder(stderr).Encode(struct {
			Level   string `json:"level"`
			Message string `json:"message"`
		}{level, message})
		return
	}
	fmt.Fprintf(stderr, "jimu lint: %s: %s\n", level, message)
}

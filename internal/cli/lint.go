package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/go-jimu/jimu/internal/lint"
	"github.com/go-jimu/jimu/internal/rules"
	"github.com/go-jimu/jimu/internal/toolchain"
)

func runLint(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("jimu lint", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print the result as one JSON object")
	selector := fs.String("rules", "", "comma-separated rule IDs or group/* patterns to run (default: every rule)")
	base := fs.String("base", "", "git revision a change is compared against for exemption expiry (default: origin/$GITHUB_BASE_REF, else origin/HEAD)")
	fs.Usage = func() {
		fmt.Fprint(stderr, "Usage: jimu lint [flags] [packages]\n\nChecks the packages (default ./...) against the go-jimu rules; ./... from the module root is a full run.\n\nFlags:\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		return ExitUsage
	}
	selected, unknown := rules.Select(*selector)
	if len(unknown) > 0 {
		fmt.Fprintf(stderr, "jimu lint: --rules %q matches no rule; go tool jimu explain lists the rule IDs and groups\n", strings.Join(unknown, ","))
		return ExitUsage
	}
	patterns := fs.Args()
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(stderr, "jimu lint: %v\n", err)
		return ExitUsage
	}
	ctx := context.Background()
	changes, err := changedFiles(ctx, dir, *base)
	if err != nil {
		fmt.Fprintf(stderr, "jimu lint: --base %s: %v\n", *base, err)
		return ExitUsage
	}
	res, err := lint.Run(ctx, lint.Config{Dir: dir, Patterns: patterns, Rules: selected, Changes: changes})
	if err != nil {
		writeNote(stderr, *asJSON, "error", err.Error())
		return ExitUsage
	}
	writeNotes(stderr, res, *asJSON)
	if *asJSON {
		if err := lint.WriteJSON(stdout, res); err != nil {
			fmt.Fprintf(stderr, "jimu lint: %v\n", err)
			return ExitUsage
		}
	} else {
		lint.WriteText(stdout, res)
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
	files, err := toolchain.ChangedFiles(ctx, dir, base)
	if err != nil {
		if explicit {
			return nil, err
		}
		return nil, nil
	}
	return &lint.Changes{Files: files}, nil
}

func writeNotes(stderr io.Writer, res *lint.Result, asJSON bool) {
	notes := make([][2]string, 0, len(res.LoadErrors)+len(res.Warnings))
	for _, e := range res.LoadErrors {
		notes = append(notes, [2]string{"error", e})
	}
	for _, w := range res.Warnings {
		notes = append(notes, [2]string{"warning", w})
	}
	for _, n := range notes {
		writeNote(stderr, asJSON, n[0], n[1])
	}
}

func writeNote(stderr io.Writer, asJSON bool, level, message string) {
	if asJSON {
		line, _ := json.Marshal(map[string]string{"level": level, "message": message})
		fmt.Fprintf(stderr, "%s\n", line)
		return
	}
	fmt.Fprintf(stderr, "jimu lint: %s: %s\n", level, message)
}

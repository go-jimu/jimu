package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/mod/semver"

	"github.com/go-jimu/jimu/internal/lint"
	"github.com/go-jimu/jimu/internal/rules"
	"github.com/go-jimu/jimu/internal/toolchain"
)

const lintUsage = "Usage: jimu lint [--rules <id|group/*>,...] [--base <rev>] [--summary | --json] [packages]; ./... (the default) from the module root is a full run"

func runLint(env Env, args []string) int {
	flags := flag.NewFlagSet("lint", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	asJSON := flags.Bool("json", false, "print the result as one JSON object")
	selector := flags.String("rules", "", "comma-separated rule IDs or group/* patterns to run; every rule by default")
	base := flags.String("base", "", "git revision a change is compared against for exemption expiry and contract/breaking; origin/$GITHUB_BASE_REF in a pull request, origin/$GITHUB_REF_NAME on a push, else origin/HEAD, by default")
	summary := flags.Bool("summary", false, "print one line per rule and directory with its count and first finding, instead of every finding")
	patterns, err := parseInterspersed(flags, args)
	if err != nil {
		return report(env, "lint", *asJSON, ExitUsage, fmt.Errorf("%w\n%s", err, lintUsage))
	}
	if *summary && *asJSON {
		return report(env, "lint", true, ExitUsage, fmt.Errorf("--summary groups the text output and --json lists every finding; pass one of them\n%s", lintUsage))
	}
	selected, unknown := rules.Select(*selector)
	if len(unknown) > 0 {
		return report(env, "lint", *asJSON, ExitUsage, fmt.Errorf("--rules %q matches no rule; go tool jimu explain lists the rule IDs and groups", strings.Join(unknown, ",")))
	}
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	dir, err := env.workDir()
	if err != nil {
		return report(env, "lint", *asJSON, ExitUsage, err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	explicit := *base != ""
	if !explicit {
		*base = toolchain.DefaultBase()
	}
	changes, err := changedFiles(ctx, dir, *base, explicit)
	if err != nil {
		return report(env, "lint", *asJSON, ExitUsage, fmt.Errorf("--base %s: %w", *base, err))
	}
	cfg := lint.Config{Dir: dir, Patterns: patterns, Rules: selected, Changes: changes, Base: *base, Version: cacheVersion(env.Jimu.Version)}
	cfg.CacheDir, err = cacheDir()
	if err != nil {
		writeNote(env.Stderr, *asJSON, "warning", err.Error())
	}
	res, err := lint.Run(ctx, cfg)
	if err != nil {
		return report(env, "lint", *asJSON, ExitUsage, err)
	}
	writeNotes(env.Stderr, res, *asJSON)
	switch {
	case *asJSON:
		if err := lint.WriteJSON(env.Stdout, res); err != nil {
			return report(env, "lint", true, ExitUsage, err)
		}
	case *summary:
		lint.WriteSummary(env.Stdout, res)
	default:
		lint.WriteText(env.Stdout, res)
	}
	if len(res.Environment) > 0 {
		return report(env, "lint", *asJSON, ExitUsage, errors.Join(res.Environment...))
	}
	if res.Failed() {
		return ExitFailure
	}
	return ExitOK
}

func cacheDir() (string, error) {
	switch dir := os.Getenv("JIMU_CACHE"); dir {
	case "off":
		return "", nil
	case "":
	default:
		return dir, nil
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("lint runs without a cache: %w; set JIMU_CACHE to a writable directory to cache results", err)
	}
	return filepath.Join(dir, "jimu"), nil
}

func cacheVersion(version string) string {
	if semver.IsValid(version) && semver.Build(version) == "" {
		return version
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(exe) //nolint:gosec // The path is this process's own executable.
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return "build-" + hex.EncodeToString(sum[:])
}

func changedFiles(ctx context.Context, dir, base string, explicit bool) (*lint.Changes, error) {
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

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

const lintUsage = "Usage: jimu lint [--rules <id|group/*>,...] [--base <rev>] [--fix] [--json] [packages]; ./... (the default) from the module root is a full run"

func runLint(env Env, args []string) int {
	flags := flag.NewFlagSet("lint", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	asJSON := flags.Bool("json", false, "print the result as one JSON object")
	selector := flags.String("rules", "", "comma-separated rule IDs or group/* patterns to run; every rule by default")
	fix := flags.Bool("fix", false, "apply the fixes rules mark safe, then lint again and report what remains")
	base := flags.String("base", "", "git revision a change is compared against for exemption expiry and contract/breaking; origin/$GITHUB_BASE_REF in a pull request, origin/$GITHUB_REF_NAME on a push, else origin/HEAD, by default")
	patterns, err := parseInterspersed(flags, args)
	if err != nil {
		return report(env, "lint", *asJSON, ExitUsage, fmt.Errorf("%w\n%s", err, lintUsage))
	}
	selected, unknown, renamed := rules.Select(*selector)
	if len(unknown) > 0 {
		return report(env, "lint", *asJSON, ExitUsage, fmt.Errorf("--rules %q matches no rule; go tool jimu explain lists the rule IDs and groups", strings.Join(unknown, ",")))
	}
	for _, notice := range renamed {
		writeNote(env.Stderr, *asJSON, "warning", notice)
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
	explicit := *base != ""
	if !explicit {
		*base = toolchain.DefaultBase()
	}
	changes, err := changedFiles(ctx, dir, *base, explicit)
	if err != nil {
		return report(env, "lint", *asJSON, ExitUsage, fmt.Errorf("--base %s: %w", *base, err))
	}
	cfg := lint.Config{Dir: dir, Patterns: patterns, Rules: selected, Changes: changes, Base: *base, Fix: *fix, Version: cacheVersion(env.Jimu.Version)}
	cfg.CacheDir, err = cacheDir()
	if err != nil {
		writeNote(env.Stderr, *asJSON, "warning", err.Error())
	}
	res, err := lint.Run(ctx, cfg)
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

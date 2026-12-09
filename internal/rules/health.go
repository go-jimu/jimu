package rules

import (
	"context"
	"errors"
	"fmt"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/mod/modfile"

	"github.com/go-jimu/jimu/internal/toolchain"
)

const (
	goJimuModules = "github.com/go-jimu/..."
	proxyTimeout  = time.Minute
)

var retractedDeps = Rule{
	ID:          "health/retracted-deps",
	Checks:      "go-jimu modules and jimu stay at versions their authors stand behind: a `[critical]` retraction fails every full run, other retractions fail changes to `go.mod` and warn otherwise; `Deprecated` warns",
	Severity:    SeverityError,
	Stage:       StageExperimental,
	Mechanism:   MechNetwork,
	Cost:        CostNetwork,
	Scope:       ScopeGlobal,
	Engineering: true,
	Global:      &Global{Command: checkRetractions},
}

var proxyCredentials = regexp.MustCompile(`(://)[^/@\s"]+@`)

func checkRetractions(ctx context.Context, env Env) ([]Finding, []string, error) {
	root := env.Model.Root
	gomod := filepath.Join(root, "go.mod")
	g := toolchain.Go{}
	proxy, err := g.Env(ctx, root, "GOPROXY")
	if err != nil {
		return nil, nil, err
	}
	if proxy == "off" {
		return nil, []string{"health/retracted-deps skipped: GOPROXY=off; point GOPROXY at a module proxy to check the go-jimu modules for retractions"}, nil
	}
	selected, err := g.Modules(ctx, root, false, goJimuModules)
	if err != nil {
		return nil, nil, err
	}
	var paths []string
	for _, m := range selected {
		if !m.Main && m.Replace == nil {
			paths = append(paths, m.Path)
		}
	}
	if len(paths) == 0 {
		return nil, nil, nil
	}
	lines, err := requireLines(gomod)
	if err != nil {
		return nil, nil, err
	}
	qctx, cancel := context.WithTimeout(ctx, proxyTimeout)
	defer cancel()
	queried, err := g.Modules(qctx, root, true, paths...)
	if err != nil {
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		if errors.Is(qctx.Err(), context.DeadlineExceeded) {
			err = fmt.Errorf("go: no answer within %s", proxyTimeout)
		}
		return []Finding{unreachableProxy(gomod, err)}, nil, nil
	}
	var found []Finding
	for _, m := range queried {
		pos := token.Position{Filename: gomod, Line: max(lines[m.Path], 1), Column: 1}
		if len(m.Retracted) > 0 {
			found = append(found, retraction(pos, m, env.Changed != nil && env.Changed("go.mod")))
		}
		if m.Deprecated != "" {
			found = append(found, Finding{Position: pos, Severity: SeverityWarning, Message: Message(
				fmt.Sprintf("%s is deprecated: %s", m.Path, strings.TrimRight(m.Deprecated, ". ")),
				Guidance{Design: "The service depends on maintained go-jimu modules", Change: "Move to the replacement the deprecation notice names, then run go mod tidy"},
			)})
		}
	}
	return found, nil, nil
}

func retraction(pos token.Position, m toolchain.Module, goModChanged bool) Finding {
	rationale := strings.TrimRight(strings.Join(m.Retracted, "; "), ". ")
	critical := strings.Contains(rationale, "[critical]")
	var severity Severity
	if !critical && !goModChanged {
		severity = SeverityWarning
	}
	kind := "retracted"
	if critical {
		kind = "retracted as critical"
	}
	target := "latest"
	if m.Update != nil {
		target = m.Update.Version
	}
	return Finding{Position: pos, Severity: severity, Message: Message(
		fmt.Sprintf("go.mod requires %s %s, which its authors %s: %s", m.Path, m.Version, kind, rationale),
		Guidance{
			Design: "The service requires go-jimu modules and jimu at versions their authors stand behind",
			Change: fmt.Sprintf("Run go get %s@%s and go mod tidy", m.Path, target),
		},
	)}
}

func unreachableProxy(gomod string, err error) Finding {
	reason := err.Error()
	for _, line := range strings.Split(reason, "\n") {
		if strings.HasPrefix(line, "go: ") {
			reason = strings.TrimPrefix(line, "go: ")
			break
		}
	}
	var severity Severity
	if os.Getenv("CI") != "true" {
		severity = SeverityWarning
	}
	return Finding{Position: token.Position{Filename: gomod, Line: 1, Column: 1}, Severity: severity, Message: Message(
		"the module proxy left unanswered whether the go-jimu modules in go.mod are retracted: "+strings.TrimRight(proxyCredentials.ReplaceAllString(reason, "$1"), ". "),
		Guidance{Design: "Every full run checks go-jimu modules against the module proxy", Change: "Make GOPROXY reachable from this machine, or set GOPROXY=off to skip the check offline"},
	)}
}

func requireLines(gomod string) (map[string]int, error) {
	data, err := os.ReadFile(gomod) //nolint:gosec // The go.mod of the module root go list reported.
	if err != nil {
		return nil, err
	}
	f, err := modfile.ParseLax(gomod, data, nil)
	if err != nil {
		return nil, err
	}
	lines := map[string]int{}
	for _, r := range f.Require {
		lines[r.Mod.Path] = r.Syntax.Start.Line
	}
	return lines, nil
}

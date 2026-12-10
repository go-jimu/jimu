package rules

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/toolchain"
)

const (
	goJimuModules = "github.com/go-jimu/..."
	jimuModule    = "github.com/go-jimu/jimu"
	upgradingJimu = "go tool jimu explain upgrading-jimu"
	proxyTimeout  = time.Minute
)

var componentsV1 = Rule{
	ID:        "health/components-v1",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: project.ComponentsModule},
	Checks:    "`go.mod` requires `github.com/go-jimu/components` v1, the package layout the rules read; on an older major, every rule and rule clause keyed on component package paths (capabilities, dependency categories, known symbols) stays inactive",
	Severity:  SeverityError,
	Mechanism: MechArtifact,
	Cost:      CostArtifacts,
	Scope:     ScopeGlobal,
	Global:    artifactGlobal(checkComponentsV1),
}

func checkComponentsV1(m *project.Model) []Finding {
	r, old := m.ComponentsBeforeV1()
	if !old {
		return nil
	}
	return []Finding{fileFinding(m, "go.mod", r.Line, "go.mod requires "+r.Path+" "+r.Version, Guidance{
		Design: "The rules read the components v1 package layout, so those for transactions, events, messaging, tasks and the other components stay inactive and their misuse goes unreported",
		Change: "Upgrade with go get " + r.Path + "@v1 and follow its CHANGELOG to the v1 packages",
	})}
}

var retractedDeps = Rule{
	ID:        "health/retracted-deps",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: project.ComponentsModule},
	Checks:    "go-jimu modules and jimu stay at versions their authors stand behind: every full run fails on a retraction whose rationale starts with `[critical]`, and a change to `go.mod` fails on any retraction; under `CI=true`, a retraction with the changed files unknown is an environment error",
	Severity:  SeverityError,
	Mechanism: MechNetwork,
	Cost:      CostNetwork,
	Scope:     ScopeGlobal,
	Global:    &Global{Command: proxyCommand("health/retracted-deps", findRetractions)},
}

var staleDeps = Rule{
	ID:        "health/stale-deps",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: project.ComponentsModule},
	Checks:    "go-jimu modules and jimu that `go.mod` already requires move to a supported version: the retractions `health/retracted-deps` leaves to this rule, and `Deprecated` modules; jimu itself moves to its newest release, since that release holds the current rules",
	Severity:  SeverityWarning,
	Mechanism: MechNetwork,
	Cost:      CostNetwork,
	Scope:     ScopeGlobal,
	Global:    &Global{Command: proxyCommand("health/stale-deps", findStaleDeps)},
}

var proxyCredentials = regexp.MustCompile(`(://)[^/@\s"]+@`)

// proxyQuery is one run's answer from the module proxy about the go-jimu modules in go.mod; reported marks its error as already returned by one health rule.
type proxyQuery struct {
	once     sync.Once
	answer   proxyAnswer
	reported bool
}

// proxyAnswer is the queried modules, or why the proxy could not be asked: skipped names an environment that leaves the check to a notice, err one that stops it.
type proxyAnswer struct {
	modules []toolchain.Module
	skipped string
	err     error
}

func (env Env) goJimuModules(ctx context.Context) proxyAnswer {
	if env.proxy == nil {
		return queryProxy(ctx, env.Model.Root)
	}
	env.proxy.once.Do(func() { env.proxy.answer = queryProxy(ctx, env.Model.Root) })
	return env.proxy.answer
}

func queryProxy(ctx context.Context, root string) proxyAnswer {
	g := toolchain.Go{}
	proxy, err := g.Env(ctx, root, "GOPROXY")
	if err != nil {
		return proxyAnswer{err: err}
	}
	if proxy == "off" {
		return proxyAnswer{skipped: "GOPROXY=off; point GOPROXY at a module proxy to check the go-jimu modules for retractions and deprecations"}
	}
	selected, err := g.Modules(ctx, root, false, goJimuModules)
	if err != nil {
		return proxyAnswer{err: err}
	}
	var paths []string
	for _, m := range selected {
		if !m.Main && m.Replace == nil {
			paths = append(paths, m.Path)
		}
	}
	if len(paths) == 0 {
		return proxyAnswer{}
	}
	qctx, cancel := context.WithTimeout(ctx, proxyTimeout)
	defer cancel()
	queried, err := g.Modules(qctx, root, true, paths...)
	switch {
	case err == nil:
		return proxyAnswer{modules: queried}
	case ctx.Err() != nil:
		return proxyAnswer{err: ctx.Err()}
	case errors.Is(qctx.Err(), context.DeadlineExceeded):
		err = fmt.Errorf("go: no answer within %s", proxyTimeout)
	}
	if inCI() {
		return proxyAnswer{err: errors.New(unreachableProxy(err, "make GOPROXY reachable from the CI runner, since the gate on critical retractions needs its answer"))}
	}
	return proxyAnswer{skipped: unreachableProxy(err, "make GOPROXY reachable from this machine, or set GOPROXY=off to skip the check offline")}
}

func inCI() bool {
	return os.Getenv("CI") == "true"
}

func unreachableProxy(err error, advice string) string {
	reason := err.Error()
	for _, line := range strings.Split(reason, "\n") {
		if strings.HasPrefix(line, "go: ") {
			reason = strings.TrimPrefix(line, "go: ")
			break
		}
	}
	reason = strings.TrimRight(proxyCredentials.ReplaceAllString(reason, "$1"), ". ")
	return "the module proxy left unanswered whether the go-jimu modules in go.mod are retracted or deprecated (" + reason + "); " + advice
}

func proxyCommand(id string, find func(env Env, modules []toolchain.Module) ([]Finding, error)) func(context.Context, Env) ([]Finding, []string, error) {
	return func(ctx context.Context, env Env) ([]Finding, []string, error) {
		a := env.goJimuModules(ctx)
		switch {
		case a.err != nil && env.proxy != nil && env.proxy.reported:
			return nil, []string{id + " skipped: the module proxy error this run reports"}, nil
		case a.err != nil:
			if env.proxy != nil {
				env.proxy.reported = true
			}
			return nil, nil, a.err
		case a.skipped != "":
			return nil, []string{id + " skipped: " + a.skipped}, nil
		}
		found, err := find(env, a.modules)
		return found, nil, err
	}
}

func requireLines(env Env) (string, map[string]int) {
	lines := map[string]int{}
	for _, r := range env.Model.Artifacts.GoMod.Requires {
		lines[r.Path] = r.Line
	}
	return filepath.Join(env.Model.Root, "go.mod"), lines
}

func requirePos(gomod string, lines map[string]int, path string) token.Position {
	return token.Position{Filename: gomod, Line: max(lines[path], 1), Column: 1}
}

func failsRetraction(env Env, m toolchain.Module) bool {
	return isCritical(m) || env.Changed != nil && env.Changed("go.mod")
}

func findRetractions(env Env, modules []toolchain.Module) ([]Finding, error) {
	gomod, lines := requireLines(env)
	var found []Finding
	for _, m := range modules {
		switch {
		case len(m.Retracted) == 0:
		case failsRetraction(env, m):
			found = append(found, retraction(requirePos(gomod, lines, m.Path), m))
		case env.Changed == nil && inCI():
			return nil, unknownChanges(env, m)
		}
	}
	return found, nil
}

func unknownChanges(env Env, m toolchain.Module) error {
	base := cmp.Or(env.Base, "the base branch")
	return fmt.Errorf("go.mod requires %s %s, which its authors retracted, and a change to go.mod fails on it, yet git cannot tell which files this change touches against %s; fetch %s (actions/checkout with fetch-depth: 0) or pass --base", m.Path, m.Version, base, base)
}

func findStaleDeps(env Env, modules []toolchain.Module) ([]Finding, error) {
	gomod, lines := requireLines(env)
	var found []Finding
	for _, m := range modules {
		pos := requirePos(gomod, lines, m.Path)
		if len(m.Retracted) > 0 && !failsRetraction(env, m) {
			found = append(found, retraction(pos, m))
		}
		if m.Path == jimuModule && len(m.Retracted) == 0 && m.Update != nil {
			found = append(found, newerJimu(pos, m))
		}
		if m.Deprecated != "" {
			found = append(found, Finding{Position: pos, Message: Message(
				fmt.Sprintf("%s is deprecated: %s", m.Path, strings.TrimRight(m.Deprecated, ". ")),
				Guidance{Design: "A deprecated module receives no further fixes, so the service keeps the defects its successor resolves", Change: "Move to the replacement the deprecation notice names, then run go mod tidy"},
			)})
		}
	}
	return found, nil
}

func newerJimu(pos token.Position, m toolchain.Module) Finding {
	return Finding{Position: pos, See: upgradingJimu, Message: Message(
		fmt.Sprintf("go.mod requires %s %s, and %s is released", m.Path, m.Version, m.Update.Version),
		Guidance{
			Design: "The newest jimu holds the current rules, so a finding of an older one may already be corrected there",
			Change: fmt.Sprintf("Run go get %s@%s and go tool jimu lint ./... in a change of its own", m.Path, m.Update.Version),
		},
	)}
}

func isCritical(m toolchain.Module) bool {
	return slices.ContainsFunc(m.Retracted, func(r string) bool { return strings.HasPrefix(strings.TrimSpace(r), "[critical]") })
}

func retraction(pos token.Position, m toolchain.Module) Finding {
	rationale := strings.TrimRight(strings.Join(m.Retracted, "; "), ". ")
	kind := "retracted"
	if isCritical(m) {
		kind = "retracted as critical"
	}
	target := "latest"
	if m.Update != nil {
		target = m.Update.Version
	}
	see := ""
	if m.Path == jimuModule {
		see = upgradingJimu
	}
	return Finding{Position: pos, See: see, Message: Message(
		fmt.Sprintf("go.mod requires %s %s, which its authors %s: %s", m.Path, m.Version, kind, rationale),
		Guidance{
			Design: "A retracted version carries the defect its authors withdrew it for, so the service runs with it",
			Change: fmt.Sprintf("Run go get %s@%s and go mod tidy", m.Path, target),
		},
	)}
}

package rules

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/skeleton"
	"github.com/go-jimu/jimu/internal/toolchain"
)

var contractBreaking = Rule{
	ID:        "contract/breaking",
	Kind:      KindDesign,
	Checks:    "`buf breaking` against the merge-base for local public, integration and task contracts (with `#subdir` when the module sits below the git root); `jimu.lint.json` rejects entries for it",
	Severity:  SeverityError,
	Mechanism: MechBuf,
	Cost:      CostArtifacts,
	When:      []project.Capability{project.CapLocalContracts},
	Scope:     ScopeGlobal,
	Global:    &Global{Command: checkContractBreaking},
}

var (
	comparedDir   = regexp.MustCompile(`^proto/[a-z][a-z0-9_]*/(public|integration|task)/`)
	breakingGuide = Guidance{
		Design:    "The published contract changed incompatibly, so its consumers break on their next call or message",
		Principle: "a published language evolves compatibly, and an incompatible change is a new version",
		Change:    "Restore the element the change removed or altered, or publish the new shape as the next v<N> package and migrate consumers to it",
	}
)

func checkContractBreaking(ctx context.Context, env Env) ([]Finding, []string, error) {
	m := env.Model
	if m.Artifacts.BufYAML == "" || env.Base == "" {
		return nil, nil, nil
	}
	git := toolchain.Git{}
	mergeBase, err := git.MergeBase(ctx, m.Root, env.Base)
	if err != nil {
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		missing := fmt.Sprintf("contract/breaking compares local contracts with the merge-base of %s and HEAD, which git cannot find here; fetch %s (actions/checkout with fetch-depth: 0) or pass --base", env.Base, env.Base)
		if os.Getenv("CI") == "true" {
			return nil, nil, errors.New(missing)
		}
		return nil, []string{missing}, nil
	}
	baseFiles, err := git.Files(ctx, m.Root, mergeBase, ".")
	if err != nil {
		return nil, nil, err
	}
	paths := comparedPaths(m, baseFiles)
	if len(paths) == 0 || !contains(baseFiles, m.Artifacts.BufYAML) {
		return nil, nil, nil
	}
	want, err := skeleton.BufVersion(m.Artifacts.BufVersion)
	if err != nil {
		return nil, nil, err
	}
	if err := toolchain.RequireBuf(ctx, toolchain.Buf{}, m.Root, want); err != nil {
		return nil, nil, err
	}
	against, err := againstInput(ctx, git, m.Root, mergeBase)
	if err != nil {
		return nil, nil, err
	}
	annotations, err := toolchain.Buf{}.Breaking(ctx, m.Root, against, paths)
	if err != nil {
		return nil, nil, err
	}
	var out []Finding
	for _, a := range annotations {
		file, line := a.Path, a.Line
		if file == "" {
			file, line = m.Artifacts.BufYAML, 1
		}
		pos := m.Position(file, max(line, 1))
		pos.Column = max(a.Column, 1)
		out = append(out, Finding{Position: pos, Message: Message(
			fmt.Sprintf("buf breaking against %s: %s (%s)", shortRev(mergeBase), strings.TrimSuffix(a.Message, "."), a.Type), breakingGuide)})
	}
	return out, nil, nil
}

func comparedPaths(m *project.Model, baseFiles []string) []string {
	set := map[string]bool{}
	add := func(file string) {
		if match := comparedDir.FindString(file); match != "" {
			set[strings.TrimSuffix(match, "/")] = true
		}
	}
	for _, f := range m.Artifacts.Protos {
		add(f.Path)
	}
	for _, f := range baseFiles {
		if strings.HasSuffix(f, ".proto") {
			add(f)
		}
	}
	paths := make([]string, 0, len(set))
	for p := range set {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return paths
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func againstInput(ctx context.Context, git toolchain.Git, root, rev string) (string, error) {
	top, err := git.TopLevel(ctx, root)
	if err != nil {
		return "", err
	}
	common, err := git.CommonDir(ctx, root)
	if err != nil {
		return "", err
	}
	input := common + "#ref=" + rev
	sub, err := filepath.Rel(top, root)
	if err != nil {
		return "", err
	}
	if sub = filepath.ToSlash(sub); sub != "." {
		input += ",subdir=" + sub
	}
	return input, nil
}

func shortRev(rev string) string {
	if len(rev) > 12 {
		return rev[:12]
	}
	return rev
}

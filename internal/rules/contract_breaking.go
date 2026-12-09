package rules

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/skeleton"
	"github.com/go-jimu/jimu/internal/toolchain"
)

var contractBreaking = Rule{
	ID:        "contract/breaking",
	Checks:    "`buf breaking` against the merge-base for local public, integration and task contracts (with `#subdir` when the module sits below the git root); `jimu.lint.json` rejects entries for it",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechBuf,
	Cost:      CostArtifacts,
	When:      []project.Capability{project.CapLocalContracts},
	Scope:     ScopeGlobal,
	Global:    &Global{Command: checkContractBreaking},
}

var (
	comparedDir     = regexp.MustCompile(`^proto/[a-z][a-z0-9_]*/(public|integration|task)/`)
	skeletonBufLine = regexp.MustCompile(`(?m)^BUF_VERSION\s*[?:]?=\s*(\S+)`)
	breakingGuide   = Guidance{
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
		return nil, []string{fmt.Sprintf("contract/breaking compares local contracts with the merge-base of %s and HEAD, which git cannot find here; fetch %s (actions/checkout with fetch-depth: 0) or pass --base", env.Base, env.Base)}, nil
	}
	baseFiles, err := git.Files(ctx, m.Root, mergeBase, ".")
	if err != nil {
		return nil, nil, err
	}
	paths := comparedPaths(m, baseFiles)
	if len(paths) == 0 || !contains(baseFiles, m.Artifacts.BufYAML) {
		return nil, nil, nil
	}
	if err := checkBufVersion(ctx, m); err != nil {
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

func checkBufVersion(ctx context.Context, m *project.Model) error {
	want := m.Artifacts.BufVersion
	if want == "" {
		want = skeletonBufVersion()
	}
	install := fmt.Sprintf("go install github.com/bufbuild/buf/cmd/buf@%s (make tools)", want)
	got, err := toolchain.Buf{}.Version(ctx, m.Root)
	if errors.Is(err, toolchain.ErrMissing) {
		return fmt.Errorf("contract/breaking needs buf %s or newer on PATH; install it with %s", want, install)
	}
	if err != nil {
		return err
	}
	if version := "v" + strings.TrimPrefix(got, "v"); !semver.IsValid(version) || semver.Compare(version, want) < 0 {
		return fmt.Errorf("buf %s is older than BUF_VERSION %s; install it with %s", got, want, install)
	}
	return nil
}

func skeletonBufVersion() string {
	data, err := skeleton.FS.ReadFile("base/files/Makefile.tmpl")
	if err != nil {
		return ""
	}
	if m := skeletonBufLine.FindSubmatch(data); m != nil {
		return string(m[1])
	}
	return ""
}

func shortRev(rev string) string {
	if len(rev) > 12 {
		return rev[:12]
	}
	return rev
}

package rules

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/skeleton"
	"github.com/go-jimu/jimu/internal/toolchain"
)

var contractBreaking = Rule{
	ID:        "contract/breaking",
	Kind:      KindDesign,
	Checks:    "`buf breaking` against the merge-base for local public, integration and task contracts (with `#subdir` when the module sits below the git root); a module of `buf.yaml` outside git's tracking, such as a link to a dependency's contracts, is read from the work tree on both sides; `jimu.lint.json` rejects entries for it",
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
	against, remove, err := againstInput(ctx, git, m.Root, mergeBase, baseFiles)
	if err != nil {
		return nil, nil, err
	}
	defer remove()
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

// againstInput returns the buf input holding the contracts at rev and a function that removes what it made: the revision itself, or, when buf.yaml at rev names modules git does not track, a repository made for the comparison, holding the tracked modules at rev beside copies of the untracked ones in the work tree.
func againstInput(ctx context.Context, git toolchain.Git, root, rev string, baseFiles []string) (string, func(), error) {
	tracked, untracked, err := bufModules(ctx, git, root, rev, baseFiles)
	if err != nil {
		return "", nil, err
	}
	if len(untracked) == 0 {
		input, err := revisionInput(ctx, git, root, rev)
		return input, func() {}, err
	}
	dir, err := os.MkdirTemp("", "jimu-breaking-")
	if err != nil {
		return "", nil, err
	}
	remove := func() { _ = os.RemoveAll(dir) }
	if err := git.Export(ctx, root, rev, dir, tracked...); err != nil {
		remove()
		return "", nil, err
	}
	for _, module := range untracked {
		if err := copyProtos(filepath.Join(root, module), filepath.Join(dir, module)); err != nil {
			remove()
			return "", nil, err
		}
	}
	if err := git.Snapshot(ctx, dir); err != nil {
		remove()
		return "", nil, err
	}
	return filepath.Join(dir, ".git") + "#ref=HEAD", remove, nil
}

// copyProtos copies the .proto files under from, links followed, to the same paths under to.
func copyProtos(from, to string) error {
	source, err := filepath.EvalSymlinks(from)
	if err != nil {
		return err
	}
	return filepath.WalkDir(source, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".proto" {
			return err
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path) //nolint:gosec // The path is a .proto file under a module buf.yaml names.
		if err != nil {
			return err
		}
		target := filepath.Join(to, rel)
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o600) //nolint:gosec // The target stays under the directory made for the comparison: rel comes from walking source.
	})
}

// bufModules splits what buf.yaml at rev needs into the paths git tracks there, buf.yaml and buf.lock included, and the module paths it does not track that the work tree holds.
func bufModules(ctx context.Context, git toolchain.Git, root, rev string, baseFiles []string) (tracked, untracked []string, err error) {
	data, err := git.Show(ctx, root, rev, "buf.yaml")
	if err != nil {
		return nil, nil, err
	}
	var config struct {
		Modules []struct {
			Path string `yaml:"path"`
		} `yaml:"modules"`
	}
	if err := yaml.Unmarshal([]byte(data), &config); err != nil {
		return nil, nil, fmt.Errorf("buf.yaml at %s: %w", shortRev(rev), err)
	}
	tracked = []string{"buf.yaml"}
	if contains(baseFiles, "buf.lock") {
		tracked = append(tracked, "buf.lock")
	}
	for _, module := range config.Modules {
		path := filepath.ToSlash(filepath.Clean(module.Path))
		switch {
		case path == "." || !filepath.IsLocal(path):
			return []string{"."}, nil, nil
		case slices.ContainsFunc(baseFiles, func(f string) bool { return strings.HasPrefix(f, path+"/") }):
			tracked = append(tracked, path)
		default:
			if _, err := os.Stat(filepath.Join(root, path)); err == nil {
				untracked = append(untracked, path)
			}
		}
	}
	return tracked, untracked, nil
}

func revisionInput(ctx context.Context, git toolchain.Git, root, rev string) (string, error) {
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

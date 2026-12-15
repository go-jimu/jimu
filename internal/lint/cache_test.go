package lint_test

import (
	"go/ast"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/lint"
	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/rules"
)

const (
	pkgA = "example.com/svc/internal/business/a/domain"
	pkgB = "example.com/svc/internal/business/b/domain"
	pkgC = "example.com/svc/internal/business/c/domain"
)

var funcNames = rules.Rule{
	ID:        "fake/func-names",
	Severity:  rules.SeverityWarning,
	Mechanism: rules.MechRegistry,
	Cost:      rules.CostSyntax,
	Scope:     rules.ScopeGlobal,
	Global: &rules.Global{
		Facts: func(*project.Model) *analysis.Analyzer {
			return &analysis.Analyzer{Name: "funcnames", Doc: "Records the function names.", ResultType: reflect.TypeFor[[]string](), Run: func(pass *analysis.Pass) (any, error) {
				var names []string
				for _, f := range pass.Files {
					for _, d := range f.Decls {
						if fd, ok := d.(*ast.FuncDecl); ok {
							names = append(names, fd.Name.Name)
						}
					}
				}
				return names, nil
			}}
		},
		Run: func(m *project.Model, facts []any) []rules.Finding {
			var names []string
			for _, f := range facts {
				names = append(names, f.([]string)...)
			}
			slices.Sort(names)
			return []rules.Finding{{Position: positionIn(m.Root, "go.mod"), Message: strings.Join(names, ",")}}
		},
	},
}

func cachedModule(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod":                          "module example.com/svc\n\ngo 1.26.0\n",
		"internal/business/a/domain/a.go": "package domain\n\nfunc LegacyA() {}\n",
		"internal/business/b/domain/b.go": "package domain\n\nimport a \"" + pkgA + "\"\n\nfunc B() { a.LegacyA() }\n",
		"internal/business/c/domain/c.go": "package domain\n\nfunc LegacyC() {}\n",
	})
	return dir
}

func runCached(t *testing.T, dir, cache string, rec *recorder) *lint.Result {
	t.Helper()
	selected := []rules.Rule{recordingRule("fake/recorded", rules.CostSyntax, rec), legacyFunc, funcNames}
	res, err := lint.Run(t.Context(), lint.Config{Dir: dir, Patterns: []string{"./..."}, Rules: selected, Registry: selected, CacheDir: cache, Version: "v0.1.0"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return res
}

func messages(res *lint.Result) []string {
	var out []string
	for _, d := range res.Diagnostics {
		out = append(out, d.Rule+" "+d.File+" "+d.Message)
	}
	return out
}

func TestAnUnchangedSecondRunIsServedFromTheCache(t *testing.T) {
	dir, cache := cachedModule(t), t.TempDir()
	first := &recorder{}
	cold := runCached(t, dir, cache, first)
	if got := first.packages(); !slices.Equal(got, []string{pkgA, pkgB, pkgC}) {
		t.Fatalf("first run analysed %q, want every package", got)
	}
	second := &recorder{}
	warm := runCached(t, dir, cache, second)
	if got := second.packages(); len(got) != 0 {
		t.Errorf("second run analysed %q, want every package served from the cache", got)
	}
	if !slices.Equal(warm.Cached, []string{pkgA, pkgB, pkgC}) || len(warm.Analysed) != 0 {
		t.Errorf("second run cached %q and analysed %q, want all cached", warm.Cached, warm.Analysed)
	}
	if !slices.Equal(messages(warm), messages(cold)) {
		t.Errorf("cached diagnostics =\n%s\nwant\n%s", strings.Join(messages(warm), "\n"), strings.Join(messages(cold), "\n"))
	}
	if !slices.Contains(messages(warm), "fake/func-names go.mod B,LegacyA,LegacyC") {
		t.Errorf("global rule did not see the cached facts: %q", messages(warm))
	}
}

func TestEveryRegisteredRuleIsServedFromTheCache(t *testing.T) {
	dir, err := filepath.Abs("testdata/svc")
	if err != nil {
		t.Fatal(err)
	}
	cfg := lint.Config{Dir: dir, Patterns: []string{"./..."}, CacheDir: t.TempDir(), Version: "v0.1.0"}
	cold, err := lint.Run(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	warm, err := lint.Run(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(warm.Analysed) != 0 || len(warm.Cached) != len(cold.Analysed) {
		t.Errorf("second run analysed %q and cached %q, want every package cached; a Global.Facts analyzer needs a ResultType that round-trips through encoding/json", warm.Analysed, warm.Cached)
	}
	if !slices.Equal(messages(warm), messages(cold)) {
		t.Errorf("cached diagnostics =\n%s\nwant\n%s", strings.Join(messages(warm), "\n"), strings.Join(messages(cold), "\n"))
	}
}

func TestEditingAPackageReanalysesItAndItsDependents(t *testing.T) {
	dir, cache := cachedModule(t), t.TempDir()
	runCached(t, dir, cache, &recorder{})
	writeFiles(t, dir, map[string]string{"internal/business/a/domain/a.go": "package domain\n\nfunc LegacyA() {}\n\nfunc LegacyA2() {}\n"})
	rec := &recorder{}
	res := runCached(t, dir, cache, rec)
	if got := rec.packages(); !slices.Equal(got, []string{pkgA, pkgB}) {
		t.Errorf("after editing a, analysed %q, want a and b, which imports it", got)
	}
	if !slices.Equal(res.Cached, []string{pkgC}) {
		t.Errorf("cached %q, want c", res.Cached)
	}
	if !slices.Contains(messages(res), "fake/func-names go.mod B,LegacyA,LegacyA2,LegacyC") {
		t.Errorf("global rule did not combine fresh and cached facts: %q", messages(res))
	}
}

func TestTheCacheKeyCoversTheVersionAndTheRuleSet(t *testing.T) {
	dir, cache := cachedModule(t), t.TempDir()
	runCached(t, dir, cache, &recorder{})
	selected := []rules.Rule{legacyFunc}
	for _, cfg := range []lint.Config{
		{Version: "v0.1.1", Rules: []rules.Rule{legacyFunc, funcNames}},
		{Version: "v0.1.0", Rules: selected},
	} {
		cfg.Dir, cfg.Patterns, cfg.Registry, cfg.CacheDir = dir, []string{"./..."}, cfg.Rules, cache
		res, err := lint.Run(t.Context(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Cached) != 0 {
			t.Errorf("version %s with %d rules was served %q from another key's cache", cfg.Version, len(cfg.Rules), res.Cached)
		}
	}
}

func TestPackagesThatFailToLoadAreNeverCached(t *testing.T) {
	dir, cache := t.TempDir(), t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod":                          "module example.com/svc\n\ngo 1.26.0\n",
		"internal/business/a/domain/a.go": illTyped,
	})
	typed := recordingRule("fake/types", rules.CostTypes, &recorder{})
	for range 2 {
		res, err := lint.Run(t.Context(), lint.Config{Dir: dir, Patterns: []string{"./..."}, Rules: []rules.Rule{typed}, Registry: []rules.Rule{typed}, CacheDir: cache, Version: "v0.1.0"})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.LoadErrors) == 0 {
			t.Fatal("the type error went unreported on a repeated run")
		}
	}
}

func TestNoCacheDirectoryMeansNoCache(t *testing.T) {
	dir := cachedModule(t)
	for range 2 {
		rec := &recorder{}
		selected := []rules.Rule{recordingRule("fake/recorded", rules.CostSyntax, rec)}
		res, err := lint.Run(t.Context(), lint.Config{Dir: dir, Patterns: []string{"./..."}, Rules: selected, Registry: selected, Version: "v0.1.0"})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Cached) != 0 || len(rec.packages()) != 3 {
			t.Errorf("without a cache directory: cached %q, analysed %q", res.Cached, rec.packages())
		}
	}
}

func TestEntriesUnusedForDaysAreTrimmed(t *testing.T) {
	dir, cache := cachedModule(t), t.TempDir()
	runCached(t, dir, cache, &recorder{})
	old := time.Now().Add(-6 * 24 * time.Hour)
	err := filepath.WalkDir(cache, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		return os.Chtimes(path, old, old)
	})
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	res := runCached(t, dir, cache, rec)
	if len(res.Cached) != 0 || len(rec.packages()) != 3 {
		t.Errorf("after six idle days: cached %q, analysed %q; want the entries trimmed", res.Cached, rec.packages())
	}
}

func TestEditingArtifactsOrUnrelatedImportsKeepsPackageCache(t *testing.T) {
	dir, cache := cachedModule(t), t.TempDir()
	writeFiles(t, dir, map[string]string{
		"README.md":                   "# Service\n",
		"configs/server/defaults.yml": "server:\n  addr: :8080\n",
	})
	runCached(t, dir, cache, &recorder{})
	writeFiles(t, dir, map[string]string{
		"README.md":                   "# Service\n\n## New Section\n",
		"configs/server/defaults.yml": "server:\n  addr: :9090\n",
	})
	rec := &recorder{}
	res := runCached(t, dir, cache, rec)
	if len(rec.packages()) != 0 || !slices.Equal(res.Cached, []string{pkgA, pkgB, pkgC}) {
		t.Errorf("after editing artifacts: analysed %q, cached %q; want all packages cached", rec.packages(), res.Cached)
	}
	writeFiles(t, dir, map[string]string{
		"internal/business/c/domain/c.go": "package domain\n\nimport \"strings\"\n\nfunc LegacyC() { _ = strings.TrimSpace(\"x\") }\n",
	})
	rec = &recorder{}
	res = runCached(t, dir, cache, rec)
	if got := rec.packages(); !slices.Equal(got, []string{pkgC}) {
		t.Errorf("after adding an unrelated import in c: analysed %q, want only c", got)
	}
	if !slices.Equal(res.Cached, []string{pkgA, pkgB}) {
		t.Errorf("after adding an unrelated import in c: cached %q, want a and b", res.Cached)
	}
}

type legacyFact struct {
	Tagged bool `json:"tagged"`
}

func (*legacyFact) AFact() {}

// objectFactRule tags functions named Legacy* with an object fact and reports the calls to tagged functions, recording the packages it runs on.
func objectFactRule(rec *recorder) rules.Rule {
	return rules.Rule{
		ID:        "fake/object-facts",
		Severity:  rules.SeverityWarning,
		Mechanism: rules.MechCustom,
		Cost:      rules.CostTypes,
		Scope:     rules.ScopePackage,
		Analyzer: func(*project.Model) *analysis.Analyzer {
			return &analysis.Analyzer{
				Name:      "fake_object_facts",
				Doc:       "Propagates legacy markers through ObjectFacts.",
				FactTypes: []analysis.Fact{(*legacyFact)(nil)},
				Run: func(pass *analysis.Pass) (any, error) {
					rec.record(pass)
					for _, f := range pass.Files {
						for _, d := range f.Decls {
							fd, ok := d.(*ast.FuncDecl)
							if ok && strings.HasPrefix(fd.Name.Name, "Legacy") {
								if obj := pass.TypesInfo.Defs[fd.Name]; obj != nil {
									pass.ExportObjectFact(obj, &legacyFact{Tagged: true})
								}
							}
						}
					}
					for _, f := range pass.Files {
						ast.Inspect(f, func(n ast.Node) bool {
							call, ok := n.(*ast.CallExpr)
							if !ok {
								return true
							}
							sel, ok := call.Fun.(*ast.SelectorExpr)
							if !ok {
								return true
							}
							obj := pass.TypesInfo.Uses[sel.Sel]
							var fact legacyFact
							if obj != nil && pass.ImportObjectFact(obj, &fact) && fact.Tagged {
								pass.Reportf(call.Pos(), "calls tagged %s", obj.Name())
							}
							return true
						})
					}
					return nil, nil
				},
			}
		},
	}
}

func runFacts(t *testing.T, dir, cache string, rec *recorder, patterns ...string) *lint.Result {
	t.Helper()
	rule := objectFactRule(rec)
	res, err := lint.Run(t.Context(), lint.Config{Dir: dir, Patterns: patterns, Rules: []rules.Rule{rule}, Registry: []rules.Rule{rule}, CacheDir: cache, Version: "v0.1.0"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return res
}

const taggedCall = "fake/object-facts internal/business/b/domain/b.go calls tagged LegacyA"

func TestAPackageLintedAloneGetsTheDiagnosticsOfAFullRun(t *testing.T) {
	dir, cache := cachedModule(t), t.TempDir()
	first := &recorder{}
	alone := runFacts(t, dir, cache, first, "./internal/business/b/...")
	if !slices.Equal(messages(alone), []string{taggedCall}) || !slices.Equal(alone.Analysed, []string{pkgB}) {
		t.Fatalf("b alone: diagnostics %q, analysed %q; want the fact of a, which the patterns leave out, and b analysed", messages(alone), alone.Analysed)
	}
	if got := first.packages(); !slices.Equal(got, []string{pkgA, pkgB}) {
		t.Errorf("b alone ran the fact analyzer on %q, want a for its facts and b", got)
	}
	writeFiles(t, dir, map[string]string{
		"internal/business/b/domain/b.go": "package domain\n\nimport a \"" + pkgA + "\"\n\nfunc B() { a.LegacyA() }\nfunc B2() {}\n",
	})
	second := &recorder{}
	again := runFacts(t, dir, cache, second, "./internal/business/b/...")
	if got := second.packages(); !slices.Equal(got, []string{pkgB}) || !slices.Equal(messages(again), []string{taggedCall}) {
		t.Errorf("b alone after editing b: ran on %q with %q; want b alone, with the facts of a from the cache", got, messages(again))
	}
	full := runFacts(t, dir, cache, &recorder{}, "./...")
	fresh := runFacts(t, dir, t.TempDir(), &recorder{}, "./...")
	if !slices.Equal(messages(full), messages(fresh)) || !slices.Contains(messages(full), taggedCall) {
		t.Errorf("full run after runs on b alone reports %q, a full run on an empty cache %q; want the same", messages(full), messages(fresh))
	}
}

func TestObjectFactsFlowAcrossPackagesAndThroughCache(t *testing.T) {
	dir, cache := cachedModule(t), t.TempDir()
	runFact := func() *lint.Result {
		t.Helper()
		return runFacts(t, dir, cache, &recorder{}, "./...")
	}
	cold := runFact()
	if !slices.Contains(messages(cold), taggedCall) {
		t.Fatalf("cold run missed cross-package ObjectFact: %q", messages(cold))
	}
	writeFiles(t, dir, map[string]string{
		"internal/business/b/domain/b.go": "package domain\n\nimport a \"" + pkgA + "\"\n\nfunc B() { a.LegacyA() }\nfunc B2() {}\n",
	})
	warm := runFact()
	if !slices.Equal(warm.Cached, []string{pkgA, pkgC}) || !slices.Equal(warm.Analysed, []string{pkgB}) {
		t.Errorf("after editing b: cached %q, analysed %q; want a,c cached and b analysed", warm.Cached, warm.Analysed)
	}
	if !slices.Contains(messages(warm), taggedCall) {
		t.Errorf("downstream package b missed cached ObjectFact from upstream package a: %q", messages(warm))
	}
}

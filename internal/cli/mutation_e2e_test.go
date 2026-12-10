package cli_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/add"
	"github.com/go-jimu/jimu/internal/cli"
	"github.com/go-jimu/jimu/internal/contract"
	"github.com/go-jimu/jimu/internal/create"
	"github.com/go-jimu/jimu/internal/lint"
	"github.com/go-jimu/jimu/internal/rules"
	"github.com/go-jimu/jimu/internal/skeleton"
	"github.com/go-jimu/jimu/internal/toolchain"
)

// The baseline service has no findings, and each mutation of it is reported by its rule and by no rule it does not name; set JIMU_E2E=1 to run it (network and buf), and JIMU_BASELINE=<dir> to keep the baseline there for writing a patch.
func TestMutationsBreakOnlyTheirRule(t *testing.T) {
	requireE2E(t)
	var selected []rules.Rule
	for _, r := range rules.All() {
		if _, excluded := unmutated[r.ID]; !excluded {
			selected = append(selected, r)
		}
	}
	baseline := baselineService(t)
	cache := t.TempDir()
	if res := lintService(t, baseline, cache, selected); len(res.Diagnostics) > 0 {
		t.Fatalf("the baseline service has findings:\n%s", describe(res))
	}
	copies := baselineCopies(t, baseline, cache, selected)
	for _, m := range loadMutations(t) {
		t.Run(m.rule+"/"+m.name, func(t *testing.T) {
			t.Parallel()
			dir := <-copies
			defer func() {
				run(t, dir, "git", "reset", "--quiet", "--hard")
				run(t, dir, "git", "clean", "--quiet", "-fd")
				copies <- dir
			}()
			run(t, dir, "git", "apply", "--whitespace=nowarn", m.patch)
			res := lintService(t, dir, cache, selected)
			reported := map[string]bool{}
			matched := false
			for _, d := range res.Diagnostics {
				reported[d.Rule] = true
				matched = matched || d.Rule == m.rule && m.want.MatchString(d.Message)
			}
			if !matched {
				t.Errorf("%s reports nothing matching %q on the mutation:\n%s", m.rule, m.want, describe(res))
			}
			for id := range reported {
				if id != m.rule && !slices.Contains(m.also, id) {
					t.Errorf("%s reports the mutation too; make the patch break %s alone, or name the rule and the reason in an also: line:\n%s", id, m.rule, describe(res))
				}
			}
			for _, id := range m.also {
				if !reported[id] {
					t.Errorf("the patch names %s under also, and the rule reports nothing; delete the line", id)
				}
			}
		})
	}
}

func baselineCopies(t *testing.T, baseline, cache string, selected []rules.Rule) chan string {
	t.Helper()
	n := min(runtime.GOMAXPROCS(0), 4)
	copies := make(chan string, n)
	for range n {
		dir := t.TempDir()
		if err := os.CopyFS(dir, os.DirFS(baseline)); err != nil {
			t.Fatal(err)
		}
		lintService(t, dir, cache, selected)
		copies <- dir
	}
	return copies
}

func baselineService(t *testing.T) string {
	t.Helper()
	repo := jimuRepo(t)
	dir := newServiceIn(t, baselineDir(t), "example.com/acme/shop", skeleton.Names())
	env := cli.Env{
		Go:    toolchain.Go{},
		Jimu:  create.Jimu{Replace: repo},
		Tools: add.Tools{Git: toolchain.Git{}, Buf: toolchain.Buf{}, Go: toolchain.Go{}, Contract: contract.Load},
		Dir:   dir,
	}
	jimu := func(args ...string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		env.Stdout, env.Stderr = &stdout, &stderr
		if code := env.Run(args); code != cli.ExitOK {
			t.Fatalf("jimu %v exit = %d\nstdout:\n%s\nstderr:\n%s", args, code, stdout.String(), stderr.String())
		}
	}
	jimu("add", "context", "order")
	commitAll(t, dir, "add order")
	run(t, dir, "go", "mod", "edit", "-require=example.com/idl@v0.0.0", "-replace=example.com/idl="+filepath.Join(repo, "internal", "contract", "testdata", "idl"))
	run(t, dir, "go", "get", "example.com/idl/gen/billing/v1")
	commitAll(t, dir, "require the IDL module")
	jimu("add", "context", "billing", "--contract", "example.com/idl/gen/billing/v1", "--service", "InvoiceService")
	commitAll(t, dir, "add billing")
	return dir
}

func baselineDir(t *testing.T) string {
	t.Helper()
	if dir := os.Getenv("JIMU_BASELINE"); dir != "" {
		return dir
	}
	return filepath.Join(t.TempDir(), "shop")
}

func lintService(t *testing.T, dir, cache string, selected []rules.Rule) *lint.Result {
	t.Helper()
	res, err := lint.Run(t.Context(), lint.Config{Dir: dir, Patterns: []string{"./..."}, Rules: selected, CacheDir: cache, Version: "mutation"})
	if err != nil {
		t.Fatalf("lint: %v", err)
	}
	if len(res.LoadErrors) > 0 || len(res.Environment) > 0 {
		t.Fatalf("the service does not load:\n%s\n%v", strings.Join(res.LoadErrors, "\n"), res.Environment)
	}
	return res
}

func describe(res *lint.Result) string {
	var b strings.Builder
	for _, d := range res.Diagnostics {
		fmt.Fprintf(&b, "%s %s:%d: %s\n", d.Rule, d.File, d.Line, d.Message)
	}
	return b.String()
}

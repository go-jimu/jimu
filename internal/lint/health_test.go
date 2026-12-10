package lint_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-jimu/jimu/internal/lint"
	"github.com/go-jimu/jimu/internal/rules"
)

const healthGoMod = `module example.com/svc

go 1.26.0

require (
	github.com/go-jimu/critical v0.1.0
	github.com/go-jimu/deprecated v0.1.0
	github.com/go-jimu/fine v0.1.0
	github.com/go-jimu/jimu v0.1.0
	github.com/go-jimu/plain v0.1.0
)
`

type proxy struct {
	URL      string
	requests atomic.Int64
}

func startProxy(t *testing.T) *proxy {
	t.Helper()
	p := &proxy{}
	files := http.FileServer(http.Dir("testdata/proxy"))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.requests.Add(1)
		files.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	p.URL = srv.URL
	return p
}

func healthModule(t *testing.T, p *proxy) string {
	t.Helper()
	t.Setenv("GOPROXY", p.URL)
	t.Setenv("GOSUMDB", "off")
	t.Setenv("GOPRIVATE", "")
	t.Setenv("GONOPROXY", "")
	t.Setenv("GONOSUMDB", "")
	t.Setenv("GOFLAGS", "-modcacherw")
	t.Setenv("GOMODCACHE", t.TempDir())
	t.Setenv("GOTOOLCHAIN", "local")
	t.Setenv("CI", "")
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod":                          healthGoMod,
		"internal/business/a/domain/a.go": "package domain\n",
	})
	cmd := exec.Command("go", "list", "-mod=mod", "-m", "all")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go list -mod=mod -m all: %v\n%s", err, out)
	}
	return dir
}

func runHealth(t *testing.T, dir string, patterns []string, changes *lint.Changes) *lint.Result {
	t.Helper()
	health := rules.InGroup("health")
	res, err := lint.Run(t.Context(), lint.Config{Dir: dir, Patterns: patterns, Rules: health, Registry: health, Changes: changes})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return res
}

func findings(res *lint.Result) map[string]lint.Diagnostic {
	out := map[string]lint.Diagnostic{}
	for _, d := range res.Diagnostics {
		subject, _, _ := strings.Cut(d.Message, ":")
		for _, m := range []string{"critical", "deprecated", "fine", "jimu", "plain"} {
			if strings.Contains(subject, "go-jimu/"+m+" ") {
				out[m] = d
			}
		}
	}
	return out
}

const (
	retracted = "health/retracted-deps"
	stale     = "health/stale-deps"
)

func TestRetractedAndDeprecatedModules(t *testing.T) {
	dir := healthModule(t, startProxy(t))
	tests := []struct {
		name    string
		changes *lint.Changes
		want    map[string]string
	}{
		{"go.mod unchanged", &lint.Changes{Files: []string{"internal/business/a/domain/a.go"}}, map[string]string{"critical": retracted, "plain": stale, "deprecated": stale, "jimu": stale}},
		{"changes unknown", nil, map[string]string{"critical": retracted, "plain": stale, "deprecated": stale, "jimu": stale}},
		{"go.mod changed", &lint.Changes{Files: []string{"go.mod"}}, map[string]string{"critical": retracted, "plain": retracted, "deprecated": stale, "jimu": stale}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := runHealth(t, dir, []string{"./..."}, tt.changes)
			got := findings(res)
			if len(got) != len(tt.want) || len(res.Diagnostics) != len(tt.want) {
				t.Errorf("findings %+v, want one for each of %v", res.Diagnostics, tt.want)
			}
			for m, id := range tt.want {
				r, _ := rules.Lookup(id)
				if got[m].Rule != id || got[m].Severity != r.Severity {
					t.Errorf("%s: reported by %s as %s, want %s as %s (%+v)", m, got[m].Rule, got[m].Severity, id, r.Severity, got[m])
				}
			}
		})
	}
}

func TestRetractionFindingsCarryTheRationaleAndTheFix(t *testing.T) {
	got := findings(runHealth(t, healthModule(t, startProxy(t)), []string{"./..."}, nil))
	crit := got["critical"]
	for _, want := range []string{"v0.1.0", "[critical] Loses outbox rows on restart; upgrade now.", "go get github.com/go-jimu/critical@v0.1.1"} {
		if !strings.Contains(crit.Message, want) {
			t.Errorf("critical finding %q lacks %q", crit.Message, want)
		}
	}
	if crit.File != "go.mod" || crit.Line != 6 {
		t.Errorf("critical finding at %s:%d, want go.mod:6, its require line", crit.File, crit.Line)
	}
	if dep := got["deprecated"]; !strings.Contains(dep.Message, "Merged into github.com/go-jimu/fine") {
		t.Errorf("deprecated finding %q lacks the notice", dep.Message)
	}
	for _, want := range []string{"v0.1.0", "v0.1.1 is released", "go get github.com/go-jimu/jimu@v0.1.1", "go tool jimu lint ./..."} {
		if !strings.Contains(got["jimu"].Message, want) {
			t.Errorf("newer jimu finding %q lacks %q", got["jimu"].Message, want)
		}
	}
	if see := got["jimu"].See; see != "go tool jimu explain upgrading-jimu" {
		t.Errorf("newer jimu finding points at %q, want the explain section on upgrading jimu", see)
	}
	if see := crit.See; !strings.HasPrefix(see, "go doc ") {
		t.Errorf("a component's finding points at %q, want the rule's go doc target", see)
	}
	for m, d := range got {
		if !guidingShape.MatchString(d.Message) {
			t.Errorf("%s finding %q does not read \"<found>. <Target state>. <Change>.\"", m, d.Message)
		}
	}
}

var guidingShape = regexp.MustCompile(`^[^ ].*[^.]\. [A-Z][^:]*[^.]\. [A-Z].*[^.]\.$`)

func TestProxyOffSkipsTheCheck(t *testing.T) {
	p := startProxy(t)
	dir := healthModule(t, p)
	t.Setenv("GOPROXY", "off")
	before := p.requests.Load()
	res := runHealth(t, dir, []string{"./..."}, nil)
	if len(res.Diagnostics) != 0 {
		t.Errorf("GOPROXY=off reported %+v, want the check skipped", res.Diagnostics)
	}
	for _, id := range []string{retracted, stale} {
		if !slices.ContainsFunc(res.Warnings, func(w string) bool { return strings.HasPrefix(w, id+" skipped: GOPROXY=off") }) {
			t.Errorf("warnings %q lack the notice that %s skipped", res.Warnings, id)
		}
	}
	if p.requests.Load() != before {
		t.Error("GOPROXY=off still reached the proxy")
	}
}

func TestPartialRunsNeverTouchTheNetwork(t *testing.T) {
	p := startProxy(t)
	dir := healthModule(t, p)
	before := p.requests.Load()
	if res := runHealth(t, dir, []string{"./internal/..."}, nil); len(res.Diagnostics) != 0 {
		t.Errorf("partial run reported %+v", res.Diagnostics)
	}
	if p.requests.Load() != before {
		t.Error("a partial run queried the module proxy")
	}
}

func TestAnUnreachableProxySkipsLocallyAndIsAnEnvironmentErrorInCI(t *testing.T) {
	dir := healthModule(t, startProxy(t))
	unreachable := httptest.NewServer(http.NotFoundHandler())
	unreachable.Close()
	t.Setenv("GOPROXY", strings.Replace(unreachable.URL, "http://", "https://jimu:s3cret@", 1))

	res := runHealth(t, dir, []string{"./..."}, nil)
	if len(res.Diagnostics) != 0 || len(res.Environment) != 0 {
		t.Errorf("CI unset: diagnostics %+v, environment %v; want only a notice", res.Diagnostics, res.Environment)
	}
	for _, id := range []string{retracted, stale} {
		if !slices.ContainsFunc(res.Warnings, func(w string) bool { return strings.HasPrefix(w, id+" skipped: the module proxy") }) {
			t.Errorf("CI unset: warnings %q lack the notice that %s skipped", res.Warnings, id)
		}
	}

	if !slices.ContainsFunc(res.Warnings, func(w string) bool { return strings.Contains(w, "GOPROXY=off") }) {
		t.Errorf("CI unset: warnings %q lack the advice to set GOPROXY=off offline", res.Warnings)
	}

	t.Setenv("CI", "true")
	res = runHealth(t, dir, []string{"./..."}, &lint.Changes{})
	if len(res.Diagnostics) != 0 || len(res.Environment) != 1 {
		t.Fatalf("CI=true: diagnostics %+v, environment %v; want one environment error for the run", res.Diagnostics, res.Environment)
	}
	if text := res.Environment[0].Error(); !strings.Contains(text, "module proxy") || strings.Contains(text, "GOPROXY=off") {
		t.Errorf("CI=true: environment error %q, want the module proxy named and the advice to make it reachable", text)
	}
	for _, text := range append(res.Warnings, errors.Join(res.Environment...).Error()) {
		if strings.Contains(text, "s3cret") {
			t.Errorf("output leaks the proxy credentials: %q", text)
		}
	}
}

func TestUnknownChangesInCIAreAnEnvironmentError(t *testing.T) {
	dir := healthModule(t, startProxy(t))
	t.Setenv("CI", "true")

	res := runHealth(t, dir, []string{"./..."}, nil)
	if len(res.Environment) != 1 || !strings.Contains(res.Environment[0].Error(), retracted+": ") || !strings.Contains(res.Environment[0].Error(), "fetch-depth: 0") {
		t.Errorf("CI=true, changes unknown: environment %v; want one %s error that asks for the base to be fetched", res.Environment, retracted)
	}

	res = runHealth(t, dir, []string{"./..."}, &lint.Changes{Files: []string{"go.mod"}})
	if len(res.Environment) != 0 || findings(res)["plain"].Rule != retracted {
		t.Errorf("CI=true, go.mod changed: environment %v, findings %+v; want plain failing %s", res.Environment, res.Diagnostics, retracted)
	}
}

func TestOneRunAsksTheProxyOnceForBothHealthRules(t *testing.T) {
	p := startProxy(t)
	dir := healthModule(t, p)
	health := rules.InGroup("health")
	var counts []int64
	for _, selected := range [][]rules.Rule{health, health[2:], health[1:]} {
		before := p.requests.Load()
		if _, err := lint.Run(t.Context(), lint.Config{Dir: dir, Patterns: []string{"./..."}, Rules: selected, Registry: health}); err != nil {
			t.Fatalf("Run: %v", err)
		}
		counts = append(counts, p.requests.Load()-before)
	}
	if counts[1] == 0 || counts[2] != counts[1] {
		t.Errorf("proxy requests after a warm-up run: %d for one health rule, %d for both; want the same nonzero count", counts[1], counts[2])
	}
}

func TestReplacedModulesAreSkipped(t *testing.T) {
	p := startProxy(t)
	dir := healthModule(t, p)
	stub := t.TempDir()
	writeFiles(t, stub, map[string]string{"go.mod": "module github.com/go-jimu/critical\n\ngo 1.26.0\n"})
	data, err := os.ReadFile(dir + "/go.mod")
	if err != nil {
		t.Fatal(err)
	}
	writeFiles(t, dir, map[string]string{"go.mod": string(data) + "\nreplace github.com/go-jimu/critical => " + stub + "\n"})
	got := findings(runHealth(t, dir, []string{"./..."}, nil))
	if _, ok := got["critical"]; ok {
		t.Errorf("a replaced module was checked: %+v", got["critical"])
	}
	if _, ok := got["plain"]; !ok {
		t.Errorf("the other modules went unchecked: %+v", got)
	}
}

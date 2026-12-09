package lint_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"regexp"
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

func retractedDeps(t *testing.T) rules.Rule {
	t.Helper()
	r, ok := rules.Lookup("health/retracted-deps")
	if !ok {
		t.Fatal("health/retracted-deps is not registered")
	}
	r.Stage = rules.StageStable
	return r
}

func runHealth(t *testing.T, dir string, patterns []string, changes *lint.Changes) *lint.Result {
	t.Helper()
	r := retractedDeps(t)
	res, err := lint.Run(t.Context(), lint.Config{Dir: dir, Patterns: patterns, Rules: []rules.Rule{r}, Registry: []rules.Rule{r}, Changes: changes})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return res
}

func findings(res *lint.Result) map[string]lint.Diagnostic {
	out := map[string]lint.Diagnostic{}
	for _, d := range res.Diagnostics {
		subject, _, _ := strings.Cut(d.Message, ":")
		for _, m := range []string{"critical", "deprecated", "fine", "plain", "proxy"} {
			if strings.Contains(subject, "go-jimu/"+m+" ") || (m == "proxy" && strings.Contains(subject, "module proxy")) {
				out[m] = d
			}
		}
	}
	return out
}

func TestRetractedAndDeprecatedModules(t *testing.T) {
	dir := healthModule(t, startProxy(t))
	tests := []struct {
		name    string
		changes *lint.Changes
		want    map[string]rules.Severity
	}{
		{"go.mod unchanged", &lint.Changes{Files: []string{"internal/business/a/domain/a.go"}}, map[string]rules.Severity{"critical": rules.SeverityError, "plain": rules.SeverityWarning, "deprecated": rules.SeverityWarning}},
		{"changes unknown", nil, map[string]rules.Severity{"critical": rules.SeverityError, "plain": rules.SeverityWarning, "deprecated": rules.SeverityWarning}},
		{"go.mod changed", &lint.Changes{Files: []string{"go.mod"}}, map[string]rules.Severity{"critical": rules.SeverityError, "plain": rules.SeverityError, "deprecated": rules.SeverityWarning}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := findings(runHealth(t, dir, []string{"./..."}, tt.changes))
			if len(got) != len(tt.want) {
				t.Errorf("findings %+v, want one for each of %v", got, tt.want)
			}
			for m, sev := range tt.want {
				if got[m].Severity != sev {
					t.Errorf("%s: severity %q, want %q (%+v)", m, got[m].Severity, sev, got[m])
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
	for m, d := range got {
		if !guidingShape.MatchString(d.Message) {
			t.Errorf("%s finding %q does not read \"<found>. <Target state>. <Change>.\"", m, d.Message)
		}
	}
}

var guidingShape = regexp.MustCompile(`^[^ ].*[^.]\. [A-Z][^:]*[^.]\. [A-Z].*[^.]\.$`)

func TestExperimentalHealthFindingsWarn(t *testing.T) {
	dir := healthModule(t, startProxy(t))
	r, _ := rules.Lookup("health/retracted-deps")
	res, err := lint.Run(t.Context(), lint.Config{Dir: dir, Patterns: []string{"./..."}, Rules: []rules.Rule{r}, Changes: &lint.Changes{Files: []string{"go.mod"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Diagnostics) == 0 || res.Failed() {
		t.Errorf("experimental health/retracted-deps: %+v, want warnings only", res.Diagnostics)
	}
}

func TestProxyOffSkipsTheCheck(t *testing.T) {
	p := startProxy(t)
	dir := healthModule(t, p)
	t.Setenv("GOPROXY", "off")
	before := p.requests.Load()
	if res := runHealth(t, dir, []string{"./..."}, nil); len(res.Diagnostics) != 0 {
		t.Errorf("GOPROXY=off reported %+v, want the check skipped", res.Diagnostics)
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

func TestAnUnreachableProxyWarnsLocallyAndFailsInCI(t *testing.T) {
	dir := healthModule(t, startProxy(t))
	unreachable := httptest.NewServer(http.NotFoundHandler())
	unreachable.Close()
	t.Setenv("GOPROXY", strings.Replace(unreachable.URL, "http://", "https://jimu:s3cret@", 1))
	for _, tt := range []struct {
		ci   string
		want rules.Severity
	}{{"", rules.SeverityWarning}, {"true", rules.SeverityError}} {
		t.Setenv("CI", tt.ci)
		got := findings(runHealth(t, dir, []string{"./..."}, nil))
		d, ok := got["proxy"]
		if !ok || d.Severity != tt.want {
			t.Errorf("CI=%q: findings %+v, want one %s about the module proxy", tt.ci, got, tt.want)
		}
		if strings.Contains(d.Message, "s3cret") {
			t.Errorf("finding leaks the proxy credentials: %q", d.Message)
		}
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

package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/cli"
)

func runIn(t *testing.T, dir string, args ...string) (int, string, string) {
	t.Helper()
	t.Chdir(dir)
	var stdout, stderr bytes.Buffer
	code := cli.Run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func fixture(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs("../lint/testdata/svc")
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func tempModule(t *testing.T, exemptions string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.com/tmp\n\ngo 1.26.0\n",
		"internal/business/order/domain/order.go": "package domain\n",
	}
	if exemptions != "" {
		files["jimu.lint.json"] = exemptions
	}
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestLintFullRunPrintsDiagnosticsAndSummary(t *testing.T) {
	code, stdout, stderr := runIn(t, fixture(t), "lint", "./...")
	if code != cli.ExitFailure {
		t.Fatalf("exit %d, want %d (error diagnostics fail); stderr:\n%s", code, cli.ExitFailure, stderr)
	}
	for _, want := range []string{
		"arch/domain-denylist [error]: internal/business/order/domain/order.go:3:8: internal/business/order/domain imports net/http (net/http) and uses http.Client. The domain model describes how a capability is reached instead of what the business needs, so a port is missing: domain expresses business capabilities and rules in its own language.",
		"See go tool jimu explain arch/domain-denylist.",
		"full run: ",
		"0 exemptions applied.",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, stdout)
		}
	}
	if !strings.Contains(stderr, `build tag "tooling"`) {
		t.Errorf("stderr lacks the unknown build tag warning:\n%s", stderr)
	}
}

func TestLintSummaryGroupsFindingsByRuleAndDirectory(t *testing.T) {
	code, stdout, stderr := runIn(t, fixture(t), "lint", "--summary", "./...")
	if code != cli.ExitFailure {
		t.Fatalf("exit %d, want %d (a summary fails as the full output does); stderr:\n%s", code, cli.ExitFailure, stderr)
	}
	line := regexp.MustCompile(`(?m)^error +arch/domain-denylist +\./internal/business/order/domain +2 +internal/business/order/domain/audit\.go:5$`)
	if !line.MatchString(stdout) {
		t.Errorf("stdout lacks the arch/domain-denylist group:\n%s", stdout)
	}
	if strings.Contains(stdout, "See go tool jimu explain arch/domain-denylist") {
		t.Errorf("stdout lists single findings:\n%s", stdout)
	}
	if errors, warnings := strings.Index(stdout, "\nerror "), strings.Index(stdout, "\nwarning "); warnings >= 0 && errors > warnings {
		t.Errorf("a warning group comes before an error group:\n%s", stdout)
	}
	for _, want := range []string{"go tool jimu lint --rules <rule> <directory> lists them.", "full run: "} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, stdout)
		}
	}
}

func TestLintSummaryAndJSONAreOneOrTheOther(t *testing.T) {
	code, _, stderr := runIn(t, fixture(t), "lint", "--summary", "--json", "./...")
	if code != cli.ExitUsage || !strings.Contains(stderr, "pass one of them") {
		t.Fatalf("exit %d, want %d and the reason; stderr:\n%s", code, cli.ExitUsage, stderr)
	}
}

func TestLintCachesResultsWhereJIMUCACHESays(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("JIMU_CACHE", cache)
	dir := tempModule(t, "")
	for range 2 {
		if code, stdout, stderr := runIn(t, dir, "lint", "--rules", "arch/*"); code != cli.ExitOK {
			t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
		}
	}
	entries, err := os.ReadDir(filepath.Join(cache, "lint"))
	if err != nil || len(entries) == 0 {
		t.Errorf("JIMU_CACHE=%s holds no lint cache (%v)", cache, err)
	}
}

func TestLintPartialRunSaysSo(t *testing.T) {
	code, stdout, _ := runIn(t, fixture(t), "lint", "./internal/business/order/...")
	if code != cli.ExitFailure || !strings.Contains(stdout, "partial run: ") {
		t.Errorf("exit %d, stdout:\n%s\nwant 1 and a partial run summary", code, stdout)
	}
}

func TestLintJSON(t *testing.T) {
	code, stdout, _ := runIn(t, fixture(t), "lint", "--json", "--rules", "arch/*")
	if code != cli.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	var res struct {
		Run         string `json:"run"`
		Diagnostics []struct {
			Rule string `json:"rule"`
			See  string `json:"see"`
		} `json:"diagnostics"`
	}
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if res.Run != "full" || len(res.Diagnostics) == 0 || res.Diagnostics[0].See != "go tool jimu explain "+res.Diagnostics[0].Rule {
		t.Errorf("result = %+v, want a full run pointing design rules at explain", res)
	}
}

func TestLintExitCodes(t *testing.T) {
	stale := `{"exemptions":[{"rule":"arch/domain-denylist","scope":"internal","count":1,"reason":"left over"}]}`
	contract := `{"exemptions":[{"rule":"contract/breaking","scope":"proto","count":1,"reason":"on purpose"}]}`
	tests := []struct {
		name       string
		dir        string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{"stale exemption fails", tempModule(t, stale), []string{"lint"}, cli.ExitFailure, "matches no diagnostic", ""},
		{"contract exemption is rejected", tempModule(t, contract), []string{"lint", "./..."}, cli.ExitUsage, "", "contract/breaking takes no exemptions"},
		{"unknown rule selector", tempModule(t, ""), []string{"lint", "--rules", "nope/*"}, cli.ExitUsage, "", `"nope/*"`},
		{"unknown flag", tempModule(t, ""), []string{"lint", "--fast"}, cli.ExitUsage, "", "fast"},
		{"no fix flag: findings are design decisions", tempModule(t, ""), []string{"lint", "--fix"}, cli.ExitUsage, "", "fix"},
		{"outside a module", t.TempDir(), []string{"lint"}, cli.ExitUsage, "", "jimu lint:"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := runIn(t, tt.dir, tt.args...)
			if code != tt.wantCode {
				t.Errorf("exit %d, want %d; stdout:\n%s\nstderr:\n%s", code, tt.wantCode, stdout, stderr)
			}
			if !strings.Contains(stdout, tt.wantStdout) || !strings.Contains(stderr, tt.wantStderr) {
				t.Errorf("stdout %q stderr %q, want %q and %q", stdout, stderr, tt.wantStdout, tt.wantStderr)
			}
		})
	}
}

func TestLintWithLocalContractsAndNoBufPrintsTheOtherFindingsAndExitsWithTheInstallCommand(t *testing.T) {
	dir := tempModule(t, "")
	contract := "syntax = \"proto3\";\n\npackage order.public.v1;\n\nmessage Order {\n  string id = 1;\n}\n"
	for name, content := range map[string]string{
		"buf.yaml":                          "version: v2\nmodules:\n- path: proto\n",
		"proto/order/public/v1/order.proto": contract,
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitCmd := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	gitCmd("init", "-q", "-b", "main")
	gitCmd("add", ".")
	gitCmd("commit", "-qm", "base")
	bin := t.TempDir()
	for _, tool := range []string{"go", "git"} {
		path, err := exec.LookPath(tool)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(path, filepath.Join(bin, tool)); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	code, stdout, stderr := runIn(t, dir, "lint", "--base", "main")
	if code != cli.ExitUsage || !strings.Contains(stderr, "go install github.com/bufbuild/buf/cmd/buf@") {
		t.Errorf("exit %d, stderr:\n%s\nwant 2 and the buf install command", code, stderr)
	}
	if !strings.Contains(stdout, "full run:") || !strings.Contains(stdout, "proto/layout-and-no-internal") {
		t.Errorf("stdout:\n%s\nwant the other rules' findings and the summary before the environment error", stdout)
	}
}

func TestLintReportsPackagesThatFailToLoad(t *testing.T) {
	dir := tempModule(t, "")
	if err := os.WriteFile(filepath.Join(dir, "internal/business/order/domain/broken.go"), []byte("package domain\n\nfunc {\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := runIn(t, dir, "lint")
	if code != cli.ExitFailure || !strings.Contains(stderr, "jimu lint: error:") {
		t.Errorf("exit %d, stderr:\n%s\nwant 1 and the load error", code, stderr)
	}
}

func TestExplain(t *testing.T) {
	tests := []struct {
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{[]string{"explain"}, cli.ExitOK, "Rule groups", ""},
		{[]string{"explain", "arch"}, cli.ExitOK, "arch rules", ""},
		{[]string{"explain", "arch/layer-direction"}, cli.ExitOK, "## arch/layer-direction", ""},
		{[]string{"explain", "workflow"}, cli.ExitOK, "make verify", ""},
		{[]string{"explain", "nope"}, cli.ExitUsage, "", `unknown name "nope"`},
		{[]string{"explain", "a", "b"}, cli.ExitUsage, "", "one name"},
	}
	for _, tt := range tests {
		var stdout, stderr bytes.Buffer
		code := cli.Run(tt.args, &stdout, &stderr)
		if code != tt.wantCode || !strings.Contains(stdout.String(), tt.wantStdout) || !strings.Contains(stderr.String(), tt.wantStderr) {
			t.Errorf("Run(%q) = %d, stdout %q, stderr %q; want %d, %q, %q", tt.args, code, stdout.String(), stderr.String(), tt.wantCode, tt.wantStdout, tt.wantStderr)
		}
	}
}

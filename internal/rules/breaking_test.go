package rules_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/lint"
	"github.com/go-jimu/jimu/internal/rules"
)

const publicOrder = `syntax = "proto3";

package order.public.v1;

option go_package = "example.com/order/gen/order/public/v1;orderpublicv1";

message Order {
  string id = 1;
  string note = 2;
}
`

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func serviceFiles(contracts map[string]string) map[string]string {
	files := map[string]string{
		"go.mod":                           "module example.com/order\n\ngo 1.26.0\n",
		"Makefile":                         "BUF_VERSION ?= v1.0.0\n",
		"internal/business/order/order.go": "// Package order is a bounded context.\npackage order\n",
	}
	if len(contracts) > 0 {
		files["buf.yaml"] = "version: v2\nbreaking:\n  use:\n  - FILE\nmodules:\n- path: proto\n"
	}
	for path, content := range contracts {
		files[path] = content
	}
	return files
}

func nestedService(t *testing.T, contracts map[string]string) (repo, module string) {
	t.Helper()
	repo = t.TempDir()
	module = filepath.Join(repo, "services", "order")
	gitIn(t, repo, "init", "-q", "-b", "main")
	writeFiles(t, module, serviceFiles(contracts))
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "-qm", "base")
	gitIn(t, repo, "checkout", "-qb", "feature")
	return repo, module
}

func lintBreaking(t *testing.T, module string) (*lint.Result, error) {
	t.Helper()
	r, ok := rules.Lookup("contract/breaking")
	if !ok {
		t.Fatal("contract/breaking is not registered")
	}
	return withEnvironment(lint.Run(t.Context(), lint.Config{Dir: module, Patterns: []string{"./..."}, Rules: []rules.Rule{r}, Base: "main"}))
}

func withEnvironment(res *lint.Result, err error) (*lint.Result, error) {
	if err == nil && res != nil && len(res.Environment) > 0 {
		err = errors.Join(res.Environment...)
	}
	return res, err
}

func requireBuf(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("buf"); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("buf is not on PATH; CI installs it with make tools")
		}
		t.Skip("buf is not on PATH; make tools installs it")
	}
}

func TestContractBreakingFailsOnABreakingChangeInANestedModule(t *testing.T) {
	requireBuf(t)
	repo, module := nestedService(t, map[string]string{
		"proto/order/public/v1/order.proto": publicOrder,
		"proto/order/private/v1/api.proto":  "syntax = \"proto3\";\n\npackage order.private.v1;\n\nmessage Req {\n  string id = 1;\n}\n",
	})
	writeFiles(t, module, map[string]string{
		"proto/order/public/v1/order.proto": strings.Replace(publicOrder, "  string note = 2;\n", "", 1),
		"proto/order/private/v1/api.proto":  "syntax = \"proto3\";\n\npackage order.private.v1;\n\nmessage Req {}\n",
	})
	gitIn(t, repo, "commit", "-qam", "drop note")
	res, err := lintBreaking(t, module)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Diagnostics) != 1 {
		t.Fatalf("diagnostics = %+v, want one for the public contract only", res.Diagnostics)
	}
	d := res.Diagnostics[0]
	if d.File != "proto/order/public/v1/order.proto" || !strings.Contains(d.Message, `"note"`) || !strings.Contains(d.Message, "FIELD_NO_DELETE") {
		t.Errorf("diagnostic = %+v", d)
	}
	r, _ := rules.Lookup("contract/breaking")
	assertGuiding(t, r, d.Message)
}

func TestContractBreakingPassesACompatibleChange(t *testing.T) {
	requireBuf(t)
	repo, module := nestedService(t, map[string]string{"proto/order/public/v1/order.proto": publicOrder})
	writeFiles(t, module, map[string]string{
		"proto/order/public/v1/order.proto":       strings.Replace(publicOrder, "  string note = 2;\n", "  string note = 2;\n  string tag = 3;\n", 1),
		"proto/order/integration/v1/placed.proto": "syntax = \"proto3\";\n\npackage order.integration.v1;\n\nmessage OrderPlaced {\n  string id = 1;\n}\n",
	})
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "-qm", "add tag")
	res, err := lintBreaking(t, module)
	if err != nil || len(res.Diagnostics) != 0 {
		t.Fatalf("Run = %+v, %v; want no diagnostics", res, err)
	}
}

func TestContractBreakingPassesWithoutLocalContracts(t *testing.T) {
	_, module := nestedService(t, nil)
	t.Setenv("PATH", toolsOnly(t, "go", "git"))
	res, err := lintBreaking(t, module)
	if err != nil || len(res.Diagnostics) != 0 {
		t.Fatalf("Run = %+v, %v; want a pass without buf", res, err)
	}
}

func TestContractBreakingNeedsBuf(t *testing.T) {
	tests := []struct {
		name    string
		version string
		want    string
	}{
		{"missing", "", "contract/breaking: buf v1.0.0 or newer is missing from PATH; install it with go install github.com/bufbuild/buf/cmd/buf@v1.0.0"},
		{"old", "0.9.0", "buf 0.9.0 is older than BUF_VERSION v1.0.0; install it with go install github.com/bufbuild/buf/cmd/buf@v1.0.0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, module := nestedService(t, map[string]string{"proto/order/public/v1/order.proto": publicOrder})
			bin := toolsOnly(t, "go", "git")
			if tt.version != "" {
				writeFiles(t, bin, map[string]string{"buf": "#!/bin/sh\necho " + tt.version + "\n"})
				if err := os.Chmod(filepath.Join(bin, "buf"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("PATH", bin)
			_, err := lintBreaking(t, module)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Run error = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestContractBreakingReportsACompileFailureAsAnEnvironmentError(t *testing.T) {
	requireBuf(t)
	repo, module := nestedService(t, map[string]string{"proto/order/public/v1/order.proto": publicOrder})
	writeFiles(t, module, map[string]string{
		"proto/order/public/v1/order.proto": strings.Replace(publicOrder, "option go_package", "import \"admission/v1/admission.proto\";\n\noption go_package", 1),
	})
	gitIn(t, repo, "commit", "-qam", "import a missing file")
	res, err := lintBreaking(t, module)
	if err == nil || !strings.Contains(err.Error(), "admission/v1/admission.proto") || !strings.Contains(err.Error(), "file does not exist") {
		t.Fatalf("Run = %+v, %v; want an error with buf's compile message", res, err)
	}
}

func TestContractBreakingCompileFailureKeepsTheOtherFindings(t *testing.T) {
	requireBuf(t)
	repo, module := nestedService(t, map[string]string{"proto/order/public/v1/order.proto": publicOrder})
	writeFiles(t, module, map[string]string{
		"proto/order/public/v1/order.proto":   strings.Replace(publicOrder, "option go_package", "import \"admission/v1/admission.proto\";\n\noption go_package", 1),
		"proto/order/internal/v1/order.proto": "syntax = \"proto3\";\n\npackage order.internal.v1;\n",
	})
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "-qm", "import a missing file and misplace a contract")
	breaking, _ := rules.Lookup("contract/breaking")
	layout, _ := rules.Lookup("proto/layout-and-no-internal")
	res, err := lint.Run(t.Context(), lint.Config{Dir: module, Patterns: []string{"./..."}, Rules: []rules.Rule{breaking, layout}, Base: "main"})
	if err != nil {
		t.Fatalf("Run: %v; an environment error belongs in Result.Environment", err)
	}
	if len(res.Environment) != 1 || !strings.Contains(res.Environment[0].Error(), "file does not exist") {
		t.Errorf("Environment = %v, want buf's compile error", res.Environment)
	}
	if len(res.Diagnostics) == 0 || res.Diagnostics[0].Rule != "proto/layout-and-no-internal" {
		t.Errorf("Diagnostics = %+v, want the layout finding reported beside the environment error", res.Diagnostics)
	}
}

func TestContractBreakingWithoutAMergeBaseWarnsLocallyAndFailsInCI(t *testing.T) {
	r, _ := rules.Lookup("contract/breaking")
	for _, ci := range []string{"", "true"} {
		t.Run("CI="+ci, func(t *testing.T) {
			_, module := nestedService(t, map[string]string{"proto/order/public/v1/order.proto": publicOrder})
			t.Setenv("CI", ci)
			res, err := withEnvironment(lint.Run(t.Context(), lint.Config{Dir: module, Patterns: []string{"./..."}, Rules: []rules.Rule{r}, Base: "origin/main"}))
			if ci == "true" {
				if err == nil || !strings.Contains(err.Error(), "fetch-depth: 0") {
					t.Fatalf("Run = %+v, %v; want an environment error naming fetch-depth: 0", res, err)
				}
				return
			}
			if err != nil || len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "fetch-depth: 0") {
				t.Fatalf("Run = %+v, %v; want one warning naming fetch-depth: 0", res, err)
			}
		})
	}
}

func toolsOnly(t *testing.T, names ...string) string {
	t.Helper()
	bin := t.TempDir()
	for _, name := range names {
		path, err := exec.LookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(path, filepath.Join(bin, name)); err != nil {
			t.Fatal(err)
		}
	}
	return bin
}

func TestContractBreakingReadsAnUntrackedModuleFromTheWorkTree(t *testing.T) {
	requireBuf(t)
	imported := strings.Replace(publicOrder, "option go_package", "import \"shared/v1/shared.proto\";\n\noption go_package", 1)
	imported = strings.Replace(imported, "  string note = 2;\n", "  string note = 2;\n  shared.v1.Money total = 3;\n", 1)
	files := serviceFiles(map[string]string{"proto/order/public/v1/order.proto": imported})
	files["buf.yaml"] += "- path: .deps/proto\n"
	files[".gitignore"] = ".deps\n"
	repo := t.TempDir()
	module := filepath.Join(repo, "services", "order")
	gitIn(t, repo, "init", "-q", "-b", "main")
	writeFiles(t, module, files)
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "-qm", "base")
	gitIn(t, repo, "checkout", "-qb", "feature")
	writeFiles(t, module, map[string]string{
		".deps/proto/shared/v1/shared.proto": "syntax = \"proto3\";\n\npackage shared.v1;\n\nmessage Money {\n  int64 units = 1;\n}\n",
		"proto/order/public/v1/order.proto":  strings.Replace(imported, "  string note = 2;\n", "", 1),
	})
	gitIn(t, repo, "commit", "-qam", "drop note")
	res, err := lintBreaking(t, module)
	if err != nil {
		t.Fatalf("Run: %v; the module git does not track is read from the work tree for both sides", err)
	}
	if len(res.Diagnostics) != 1 || !strings.Contains(res.Diagnostics[0].Message, "FIELD_NO_DELETE") {
		t.Fatalf("diagnostics = %+v, want the deleted field", res.Diagnostics)
	}
}

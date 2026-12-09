package skeleton_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/render"
	"github.com/go-jimu/jimu/internal/skeleton"
)

func TestMakeIntegrationRunsOnlyTheIntegrationTaggedTests(t *testing.T) {
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make is not on PATH")
	}
	makefile, err := render.Text(skeleton.FS, "base/files/Makefile.tmpl", nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	files := map[string]string{
		"Makefile":                    string(makefile),
		"go.mod":                      "module example.com/svc\n\ngo 1.26.0\n",
		"a/a_test.go":                 "package a\n\nimport \"testing\"\n\nfunc TestUnit(t *testing.T) { t.Fatal(\"make integration ran a unit test\") }\n",
		"a/store_integration_test.go": "//go:build integration\n\npackage a\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestStore(t *testing.T) {\n\tif err := os.WriteFile(os.Getenv(\"MARKER\"), nil, 0o600); err != nil {\n\t\tt.Fatal(err)\n\t}\n}\n",
		"b/b_test.go":                 "package b\n\nimport \"testing\"\n\nfunc TestOther(t *testing.T) { t.Fatal(\"make integration ran a unit test\") }\n",
	}
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	marker := filepath.Join(t.TempDir(), "ran")
	cmd := exec.CommandContext(t.Context(), "make", "integration")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "MARKER="+marker)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("make integration: %v\n%s", err, out)
	}
	if _, err := os.Stat(marker); err != nil || strings.Contains(string(out), "ran a unit test") {
		t.Fatalf("make integration did not run exactly the integration test (marker: %v):\n%s", err, out)
	}
}

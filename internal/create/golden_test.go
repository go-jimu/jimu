package create_test

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/create"
	"github.com/go-jimu/jimu/internal/skeleton"
	"golang.org/x/tools/txtar"
)

var update = flag.Bool("update", false, "rewrite the golden files from the current skeleton")

// Every capability combination renders exactly testdata/<combination>.txtar; run go test ./internal/create -update after an intended change.
func TestSkeletonMatchesGolden(t *testing.T) {
	var want []string
	for _, capabilities := range skeleton.Combinations() {
		name := goldenName(capabilities)
		want = append(want, name)
		t.Run(name, func(t *testing.T) {
			service, err := create.Plan(create.Request{
				Module:       "example.com/acme/order",
				Dir:          filepath.Join(t.TempDir(), "order"),
				Capabilities: capabilities,
				Jimu:         create.Jimu{Version: "v0.1.0"},
			})
			if err != nil {
				t.Fatal(err)
			}
			archive := &txtar.Archive{}
			for _, f := range service.Plan.Files {
				archive.Files = append(archive.Files, txtar.File{Name: f.Path, Data: f.Data})
			}
			got := txtar.Format(archive)

			golden := filepath.Join("testdata", name)
			if *update {
				if err := os.WriteFile(golden, got, 0o600); err != nil {
					t.Fatal(err)
				}
				return
			}
			wantData, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("%v; run go test ./internal/create -update to create it", err)
			}
			if !bytes.Equal(got, wantData) {
				t.Fatalf("skeleton differs from %s; review the change, then rerun with -update to accept it", golden)
			}
		})
	}

	entries, err := os.ReadDir("testdata")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".txtar") && !slices.Contains(want, e.Name()) {
			t.Errorf("testdata/%s matches no capability combination; delete it", e.Name())
		}
	}
}

func goldenName(capabilities []string) string {
	return strings.Join(skeleton.Layers(capabilities), "+") + ".txtar"
}

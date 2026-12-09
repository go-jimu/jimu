package create_test

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-jimu/jimu/internal/create"
	"golang.org/x/tools/txtar"
)

var update = flag.Bool("update", false, "rewrite the golden files from the current skeleton")

// The base skeleton renders exactly testdata/base.txtar; run go test ./internal/create -update after an intended change.
func TestBaseSkeletonMatchesGolden(t *testing.T) {
	service, err := create.Plan(create.Request{
		Module: "example.com/acme/order",
		Dir:    filepath.Join(t.TempDir(), "order"),
		Jimu:   create.Jimu{Version: "v0.2.0"},
	})
	if err != nil {
		t.Fatal(err)
	}
	archive := &txtar.Archive{}
	for _, f := range service.Plan.Files {
		archive.Files = append(archive.Files, txtar.File{Name: f.Path, Data: f.Data})
	}
	got := txtar.Format(archive)

	golden := filepath.Join("testdata", "base.txtar")
	if *update {
		if err := os.WriteFile(golden, got, 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("base skeleton differs from %s; review the change, then rerun with -update to accept it", golden)
	}
}

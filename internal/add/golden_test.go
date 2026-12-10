package add_test

import (
	"bytes"
	"context"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/add"
	"github.com/go-jimu/jimu/internal/project"
	"golang.org/x/tools/txtar"
)

var update = flag.Bool("update", false, "rewrite the golden files from the current skeleton")

// add order renders exactly testdata/<database>/<golden>.txtar on each database, created files and edited files alike; run go test ./internal/add -update after an intended change.
func TestContextMatchesGolden(t *testing.T) {
	for _, database := range project.Databases {
		t.Run(string(database), func(t *testing.T) {
			contextGoldens(t, database)
		})
	}
}

func contextGoldens(t *testing.T, database project.Database) {
	for golden, req := range map[string]add.Request{
		"order":   {Name: "order"},
		"billing": {Name: "billing", Aggregate: "InvoiceLine", Contract: "example.com/idl/gen/billing/v1", Service: "InvoiceService"},
	} {
		t.Run(golden, func(t *testing.T) {
			req.Dir = newServiceOn(t, database)
			c, err := add.Plan(context.Background(), req, tools(&fakeGo{}))
			if err != nil {
				t.Fatal(err)
			}
			archive := &txtar.Archive{Comment: []byte(strings.Join([]string{
				"dirs: " + strings.Join(c.Plan.Dirs, " "),
				"generate: " + c.Generate,
				"get: " + strings.Join(c.Get, " "),
				"build: " + strings.Join(c.Build, " "),
				"",
			}, "\n"))}
			for _, f := range append(c.Plan.Files, c.Plan.Edits...) {
				archive.Files = append(archive.Files, txtar.File{Name: f.Path, Data: f.Data})
			}
			got := txtar.Format(archive)

			name := filepath.Join("testdata", string(database), golden+".txtar")
			if *update {
				if err := writeGolden(name, got); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("add %s differs from %s; review the change, then rerun with -update to accept it", req.Name, name)
			}
		})
	}
}

func writeGolden(name string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	return os.WriteFile(name, data, 0o600)
}

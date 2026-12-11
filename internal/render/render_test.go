package render_test

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/go-jimu/jimu/internal/render"
)

type data struct {
	Module string
}

func TestRenderFillsLayerFilesWithData(t *testing.T) {
	fsys := fstest.MapFS{
		"base/files/go.mod.tmpl":               {Data: []byte("module [[.Module]]\n")},
		"base/files/cmd/server/main.go.tmpl":   {Data: []byte("package main\nimport \"[[.Module]]/internal/pkg/runtime\"\nvar _ = runtime.Module\n")},
		"base/files/configs/defaults.yml.tmpl": {Data: []byte("name: ${{ value }}\n")},
	}

	files, err := render.Render(fsys, []string{"base"}, "", data{Module: "example.com/acme/order"})
	if err != nil {
		t.Fatal(err)
	}

	assertFiles(t, files, map[string]string{
		"cmd/server/main.go":   "package main\n\nimport \"example.com/acme/order/internal/pkg/runtime\"\n\nvar _ = runtime.Module\n",
		"configs/defaults.yml": "name: ${{ value }}\n",
		"go.mod":               "module example.com/acme/order\n",
	})
}

func TestRenderFillsBaseSlotsFromLaterLayersInOrder(t *testing.T) {
	fsys := fstest.MapFS{
		"base/files/defaults.yml.tmpl": {Data: []byte("logger: {}\n[[slot \"defaults\"]]connect: {}\n")},
		"outbox/slots/defaults.tmpl":   {Data: []byte("outbox: {}\n")},
		"outbox/files/outbox.txt.tmpl": {Data: []byte("[[.Module]]\n")},
		"tasks/slots/defaults.tmpl":    {Data: []byte("task: {}\n")},
	}

	files, err := render.Render(fsys, []string{"base", "outbox", "tasks"}, "", data{Module: "m"})
	if err != nil {
		t.Fatal(err)
	}

	assertFiles(t, files, map[string]string{
		"defaults.yml": "logger: {}\noutbox: {}\ntask: {}\nconnect: {}\n",
		"outbox.txt":   "m\n",
	})
}

func TestRenderTakesEachLayersSharedPartAndTheChosenVariant(t *testing.T) {
	fsys := fstest.MapFS{
		"base/files/defaults.yml.tmpl":              {Data: []byte("logger: {}\n[[slot \"defaults\"]]")},
		"base/files/shared.txt.tmpl":                {Data: []byte("shared\n")},
		"base/mysql/files/schema.sql.tmpl":          {Data: []byte("-- mysql\n")},
		"base/postgresql/files/schema.sql.tmpl":     {Data: []byte("-- postgresql\n")},
		"outbox/slots/defaults.tmpl":                {Data: []byte("outbox: {}\n")},
		"outbox/postgresql/slots/defaults.tmpl":     {Data: []byte("outbox-store: {}\n")},
		"outbox/postgresql/files/store.txt.tmpl":    {Data: []byte("[[.Module]]\n")},
		"outbox/mysql/files/internal/mysql.go.tmpl": {Data: []byte("package internal\n")},
	}

	files, err := render.Render(fsys, []string{"base", "outbox"}, "postgresql", data{Module: "m"})
	if err != nil {
		t.Fatal(err)
	}

	assertFiles(t, files, map[string]string{
		"defaults.yml": "logger: {}\noutbox: {}\noutbox-store: {}\n",
		"schema.sql":   "-- postgresql\n",
		"shared.txt":   "shared\n",
		"store.txt":    "m\n",
	})
}

func TestRenderRejectsAMalformedSkeleton(t *testing.T) {
	tests := []struct {
		name string
		fsys fstest.MapFS
		want string
	}{
		{
			name: "slot no template calls",
			fsys: fstest.MapFS{
				"base/files/a.txt.tmpl":  {Data: []byte("a\n")},
				"outbox/slots/typo.tmpl": {Data: []byte("x\n")},
			},
			want: `[[slot "typo"]]`,
		},
		{
			name: "file without the template suffix",
			fsys: fstest.MapFS{"base/files/main.go": {Data: []byte("package main\n")}},
			want: "main.go.tmpl",
		},
		{
			name: "two layers render one path",
			fsys: fstest.MapFS{
				"base/files/a.txt.tmpl":   {Data: []byte("a\n")},
				"outbox/files/a.txt.tmpl": {Data: []byte("b\n")},
			},
			want: "share it between layers through a slot",
		},
		{
			name: "a layer and its variant render one path",
			fsys: fstest.MapFS{
				"base/files/a.txt.tmpl":       {Data: []byte("a\n")},
				"base/mysql/files/a.txt.tmpl": {Data: []byte("b\n")},
			},
			want: "base and base/mysql both render a.txt",
		},
		{
			name: "Go file that does not parse",
			fsys: fstest.MapFS{"base/files/main.go.tmpl": {Data: []byte("package main\nfunc {\n")}},
			want: "gofmt-clean",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			layers := []string{"base"}
			if _, err := fs.Stat(tt.fsys, "outbox"); err == nil {
				layers = append(layers, "outbox")
			}
			_, err := render.Render(tt.fsys, layers, "mysql", data{Module: "m"})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Render() error = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func assertFiles(t *testing.T, files []render.File, want map[string]string) {
	t.Helper()
	if len(files) != len(want) {
		t.Fatalf("rendered %d files [%s], want %d", len(files), paths(files), len(want))
	}
	for _, f := range files {
		w, ok := want[f.Path]
		if !ok {
			t.Errorf("unexpected file %s", f.Path)
			continue
		}
		if string(f.Data) != w {
			t.Errorf("%s =\n%s\nwant\n%s", f.Path, f.Data, w)
		}
	}
}

func paths(files []render.File) string {
	p := make([]string, 0, len(files))
	for _, f := range files {
		p = append(p, f.Path)
	}
	return strings.Join(p, " ")
}

package skeleton_test

import (
	"bytes"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/skeleton"
)

// action is a template action, which the [[ ]] delimiters open and close.
var action = regexp.MustCompile(`\[\[.*?\]\]`)

// A layer holds files/, slots/, its own templates and a directory per database, so a misspelt database directory cannot go unrendered.
func TestLayersHoldOnlyDatabaseDirectories(t *testing.T) {
	layers, err := fs.ReadDir(skeleton.FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, layer := range layers {
		entries, err := fs.ReadDir(skeleton.FS, layer.Name())
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() && name != "files" && name != "slots" && !slices.Contains(project.Databases, project.Database(name)) {
				t.Errorf("%s/%s: a layer's directories are files, slots and one per database (%s)", layer.Name(), name, project.Databases)
			}
		}
	}
}

// A database's directory holds only what differs: a file both databases render alike lives once, in the layer's shared part.
func TestNoFileIsStoredOncePerDatabase(t *testing.T) {
	first, second := project.Databases[0], project.Databases[1]
	err := fs.WalkDir(skeleton.FS, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		layer, rest, _ := strings.Cut(name, "/")
		inFirst, ok := strings.CutPrefix(rest, string(first)+"/")
		if !ok {
			return nil
		}
		other, err := fs.ReadFile(skeleton.FS, path.Join(layer, string(second), inFirst))
		if err != nil {
			return nil
		}
		data, err := fs.ReadFile(skeleton.FS, name)
		if err != nil {
			return err
		}
		if bytes.Equal(data, other) {
			t.Errorf("%s: %s and %s hold it alike; move it to %s", inFirst, path.Join(layer, string(first)), path.Join(layer, string(second)), layer)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The database is chosen by the directory a template lives in, so no template action names a database.
func TestNoTemplateBranchesOnTheDatabase(t *testing.T) {
	named := regexp.MustCompile(`(?i)database|mysql|postgres`)
	err := fs.WalkDir(skeleton.FS, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(skeleton.FS, name)
		if err != nil {
			return err
		}
		for _, a := range action.FindAll(data, -1) {
			if named.Match(a) {
				t.Errorf("%s: %s names the database; put what differs in the layer's directory for each database", name, a)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

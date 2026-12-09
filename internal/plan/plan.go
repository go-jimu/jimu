package plan

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// File is a file to create, its Path slash-separated and relative to the root.
type File struct {
	Path string
	Data []byte
}

// Plan is every change a command makes, computed before anything is written.
type Plan struct {
	Files []File
}

// Paths returns the path of every file the plan creates, in plan order.
func (p Plan) Paths() []string {
	paths := make([]string, len(p.Files))
	for i, f := range p.Files {
		paths[i] = f.Path
	}
	return paths
}

// Applied records what Apply created, so Rollback can remove it.
type Applied struct {
	dirs  []string
	files []string
}

// Apply writes the plan under root, creating root and missing directories, and rolls back on failure.
func (p Plan) Apply(root string) (*Applied, error) {
	a := &Applied{}
	for _, f := range p.Files {
		if err := a.create(root, f); err != nil {
			return nil, errors.Join(err, a.Rollback())
		}
	}
	return a, nil
}

func (a *Applied) create(root string, f File) error {
	if !fs.ValidPath(f.Path) {
		return fmt.Errorf("plan path %q is outside %s", f.Path, root)
	}
	name := filepath.Join(root, filepath.FromSlash(f.Path))
	if err := a.mkdirAll(filepath.Dir(name)); err != nil {
		return err
	}
	file, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) //nolint:gosec // Generated source is world-readable like any checkout.
	if err != nil {
		return err
	}
	a.files = append(a.files, name)
	_, err = file.Write(f.Data)
	return errors.Join(err, file.Close())
}

func (a *Applied) mkdirAll(dir string) error {
	info, err := os.Stat(dir)
	if err == nil {
		if !info.IsDir() {
			return fmt.Errorf("%s is a file; the plan needs a directory there", dir)
		}
		return nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := a.mkdirAll(filepath.Dir(dir)); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o755); err != nil { //nolint:gosec // Generated directories are world-readable like any checkout.
		return err
	}
	if !a.inCreatedDir(dir) {
		a.dirs = append(a.dirs, dir)
	}
	return nil
}

func (a *Applied) inCreatedDir(name string) bool {
	return slices.ContainsFunc(a.dirs, func(dir string) bool {
		rel, err := filepath.Rel(dir, name)
		return err == nil && filepath.IsLocal(rel)
	})
}

// Rollback removes every directory Apply created, with whatever later commands put in it, and every file it created elsewhere.
func (a *Applied) Rollback() error {
	var errs []error
	for _, name := range slices.Backward(a.files) {
		if !a.inCreatedDir(name) {
			errs = append(errs, os.Remove(name))
		}
	}
	for _, dir := range slices.Backward(a.dirs) {
		errs = append(errs, os.RemoveAll(dir))
	}
	return errors.Join(errs...)
}

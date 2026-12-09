package plan

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// File is a file to create or edit, its Path slash-separated and relative to the root.
type File struct {
	Path string
	Data []byte
}

// Plan is every change a command makes, computed before anything is written.
type Plan struct {
	// Files are created; each must not exist.
	Files []File
	// Edits replace the content of files that must exist.
	Edits []File
	// Dirs are created empty for later commands to fill; each must not exist.
	Dirs []string
	// Preserve names files later commands may change or create.
	Preserve []string
}

// Paths returns the path of every file the plan creates, in plan order.
func (p Plan) Paths() []string {
	paths := make([]string, len(p.Files))
	for i, f := range p.Files {
		paths[i] = f.Path
	}
	return paths
}

type saved struct {
	name    string
	data    []byte
	mode    fs.FileMode
	existed bool
}

// Applied records what Apply changed, so Rollback can undo it.
type Applied struct {
	dirs  []string
	files []string
	saved []saved
}

// Apply writes the plan under root, creating root and missing directories, and rolls back on failure.
func (p Plan) Apply(root string) (*Applied, error) {
	a := &Applied{}
	if err := a.apply(root, p); err != nil {
		return nil, errors.Join(err, a.Rollback())
	}
	return a, nil
}

func (a *Applied) apply(root string, p Plan) error {
	for _, e := range p.Edits {
		if err := a.save(root, e.Path, true); err != nil {
			return err
		}
	}
	for _, name := range p.Preserve {
		if err := a.save(root, name, false); err != nil {
			return err
		}
	}
	for _, dir := range p.Dirs {
		if err := a.createDir(root, dir); err != nil {
			return err
		}
	}
	for _, f := range p.Files {
		if err := a.create(root, f); err != nil {
			return err
		}
	}
	for _, e := range p.Edits {
		if err := edit(root, e); err != nil {
			return err
		}
	}
	return nil
}

func join(root, rel string) (string, error) {
	if !fs.ValidPath(rel) {
		return "", fmt.Errorf("plan path %q is outside %s", rel, root)
	}
	return filepath.Join(root, filepath.FromSlash(rel)), nil
}

func (a *Applied) save(root, rel string, mustExist bool) error {
	name, err := join(root, rel)
	if err != nil {
		return err
	}
	info, err := os.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) && !mustExist {
		a.saved = append(a.saved, saved{name: name})
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file; the plan edits only regular files", name)
	}
	data, err := os.ReadFile(name) //nolint:gosec // The path is the plan's own, checked to stay under root.
	if err != nil {
		return err
	}
	a.saved = append(a.saved, saved{name: name, data: data, mode: info.Mode().Perm(), existed: true})
	return nil
}

func edit(root string, e File) error {
	name, err := join(root, e.Path)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(name, os.O_WRONLY|os.O_TRUNC, 0) //nolint:gosec // The path is the plan's own, checked to stay under root.
	if err != nil {
		return err
	}
	_, err = file.Write(e.Data)
	return errors.Join(err, file.Close())
}

func (a *Applied) createDir(root, rel string) error {
	dir, err := join(root, rel)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(dir); err == nil {
		return fmt.Errorf("%s: %w; the plan creates it for generated files", dir, fs.ErrExist)
	}
	return a.mkdirAll(dir)
}

func (a *Applied) create(root string, f File) error {
	name, err := join(root, f.Path)
	if err != nil {
		return err
	}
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

// Rollback removes what Apply created, with whatever later commands put in it, and restores every edited or preserved file byte for byte.
func (a *Applied) Rollback() error {
	var errs []error
	for _, name := range slices.Backward(a.files) {
		if !a.inCreatedDir(name) {
			errs = append(errs, ignoreMissing(os.Remove(name)))
		}
	}
	for _, dir := range slices.Backward(a.dirs) {
		errs = append(errs, os.RemoveAll(dir))
	}
	for _, s := range a.saved {
		errs = append(errs, s.restore())
	}
	return errors.Join(errs...)
}

func (s saved) restore() error {
	if !s.existed {
		return ignoreMissing(os.Remove(s.name))
	}
	if err := os.WriteFile(s.name, s.data, s.mode); err != nil {
		return err
	}
	return os.Chmod(s.name, s.mode)
}

func ignoreMissing(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

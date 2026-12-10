package render

import (
	"bytes"
	"errors"
	"fmt"
	"go/format"
	"io/fs"
	"path"
	"slices"
	"strings"
	"text/template"
)

// File is one rendered file, its Path slash-separated and relative to the output root.
type File struct {
	Path string
	Data []byte
}

const (
	suffix     = ".tmpl"
	leftDelim  = "[["
	rightDelim = "]]"
)

type renderer struct {
	fsys  fs.FS
	parts []string
	data  any
	slots map[string][]string
	used  map[string]bool
}

// Render renders the files of layers, in order, on variant from fsys with data; see the package doc for the layout.
func Render(fsys fs.FS, layers []string, variant string, data any) ([]File, error) {
	parts, err := partsOf(fsys, layers, variant)
	if err != nil {
		return nil, err
	}
	r := &renderer{fsys: fsys, parts: parts, data: data, slots: map[string][]string{}, used: map[string]bool{}}
	if err := r.loadSlots(); err != nil {
		return nil, err
	}
	files, err := r.renderParts()
	if err != nil {
		return nil, err
	}
	if err := r.checkSlotsUsed(); err != nil {
		return nil, err
	}
	return files, nil
}

// Files renders the files of one layer on variant from fsys with data and leaves its slots out, for a layer a command adds to a service that exists.
func Files(fsys fs.FS, layer, variant string, data any) ([]File, error) {
	parts, err := partsOf(fsys, []string{layer}, variant)
	if err != nil {
		return nil, err
	}
	r := &renderer{fsys: fsys, parts: parts, data: data, slots: map[string][]string{}, used: map[string]bool{}}
	return r.renderParts()
}

// Text renders the single template name from fsys with data, for text a command adds to an existing file.
func Text(fsys fs.FS, name string, data any) ([]byte, error) {
	r := &renderer{fsys: fsys, data: data, slots: map[string][]string{}, used: map[string]bool{}}
	text, err := r.execute(name)
	if err != nil {
		return nil, err
	}
	return []byte(text), nil
}

// partsOf returns the directories that render layers on variant: each layer, then its variant directory when it has one.
func partsOf(fsys fs.FS, layers []string, variant string) ([]string, error) {
	var parts []string
	for _, layer := range layers {
		if _, err := fs.Stat(fsys, layer); err != nil {
			return nil, fmt.Errorf("layer %s: %w", layer, err)
		}
		parts = append(parts, layer)
		if variant == "" {
			continue
		}
		own := path.Join(layer, variant)
		if _, err := fs.Stat(fsys, own); err == nil {
			parts = append(parts, own)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	return parts, nil
}

func (r *renderer) renderParts() ([]File, error) {
	var files []File
	owner := map[string]string{}
	for _, part := range r.parts {
		partFiles, err := r.renderPart(part)
		if err != nil {
			return nil, err
		}
		for _, f := range partFiles {
			if prev, ok := owner[f.Path]; ok {
				return nil, fmt.Errorf("%s and %s both render %s; give the file to one of them, and share it between layers through a slot", prev, part, f.Path)
			}
			owner[f.Path] = part
			files = append(files, f)
		}
	}
	slices.SortFunc(files, func(a, b File) int { return strings.Compare(a.Path, b.Path) })
	return files, nil
}

func (r *renderer) loadSlots() error {
	for _, part := range r.parts {
		dir := path.Join(part, "slots")
		entries, err := fs.ReadDir(r.fsys, dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		for _, e := range entries {
			name, ok := strings.CutSuffix(e.Name(), suffix)
			if e.IsDir() || !ok {
				return fmt.Errorf("%s/%s: a slot is a file named <slot>%s", dir, e.Name(), suffix)
			}
			text, err := r.execute(path.Join(dir, e.Name()))
			if err != nil {
				return err
			}
			r.slots[name] = append(r.slots[name], text)
		}
	}
	return nil
}

func (r *renderer) checkSlotsUsed() error {
	var unused []string
	for name := range r.slots {
		if !r.used[name] {
			unused = append(unused, name)
		}
	}
	if len(unused) == 0 {
		return nil
	}
	slices.Sort(unused)
	return fmt.Errorf("slots %s are filled by a layer and need a template that calls [[slot %q]]", strings.Join(unused, ", "), unused[0])
}

func (r *renderer) renderPart(part string) ([]File, error) {
	root := path.Join(part, "files")
	if _, err := fs.Stat(r.fsys, root); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var files []File
	err := fs.WalkDir(r.fsys, root, func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, ok := strings.CutSuffix(strings.TrimPrefix(name, root+"/"), suffix)
		if !ok {
			return fmt.Errorf("%s: rename it %s%s, the suffix every skeleton file carries", name, name, suffix)
		}
		out, err := r.renderPath(rel)
		if err != nil {
			return err
		}
		text, err := r.execute(name)
		if err != nil {
			return err
		}
		data, err := formatFile(out, []byte(text))
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		files = append(files, File{Path: out, Data: data})
		return nil
	})
	return files, err
}

func (r *renderer) renderPath(rel string) (string, error) {
	tmpl, err := r.newTemplate(rel).Parse(rel)
	if err != nil {
		return "", err
	}
	var buf strings.Builder
	if err := tmpl.Execute(&buf, r.data); err != nil {
		return "", err
	}
	out := buf.String()
	if !fs.ValidPath(out) {
		return "", fmt.Errorf("%s renders to %q, which is outside the output root", rel, out)
	}
	return out, nil
}

func (r *renderer) execute(name string) (string, error) {
	text, err := fs.ReadFile(r.fsys, name)
	if err != nil {
		return "", err
	}
	tmpl, err := r.newTemplate(name).Parse(string(text))
	if err != nil {
		return "", err
	}
	var buf strings.Builder
	if err := tmpl.Execute(&buf, r.data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func (r *renderer) newTemplate(name string) *template.Template {
	return template.New(name).
		Delims(leftDelim, rightDelim).
		Option("missingkey=error").
		Funcs(template.FuncMap{"slot": r.slot})
}

func (r *renderer) slot(name string) string {
	r.used[name] = true
	return strings.Join(r.slots[name], "")
}

func formatFile(name string, data []byte) ([]byte, error) {
	if path.Ext(name) != ".go" {
		return data, nil
	}
	formatted, err := format.Source(data)
	if err != nil {
		return nil, fmt.Errorf("render a gofmt-clean Go file: %w", err)
	}
	return bytes.Clone(formatted), nil
}

package project

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"golang.org/x/mod/modfile"
)

// Artifacts are the facts read from a service's non-Go files; every Path is module-relative with forward slashes.
type Artifacts struct {
	Schemas    []Schema
	Patches    []Patch
	Defaults   []Defaults
	Protos     []ProtoFile
	Gen        []GenFile
	GoMod      GoMod
	GenRoot    string
	BufYAML    string
	BufVersion string
	Readme     *Readme
	// BusinessDirs maps each context to the sorted directories under internal/business/<ctx> holding non-test Go files.
	BusinessDirs map[string][]string
}

// GenFile is a Go file under the generated-code root and whether it carries a generated-code header.
type GenFile struct {
	Path      string
	Generated bool
}

// GoMod is the module go.mod declares and what it requires.
type GoMod struct {
	Module   string
	Go       string
	Requires []Requirement
}

// Requirement is one require line of go.mod and the line number it sits on.
type Requirement struct {
	Path     string
	Version  string
	Indirect bool
	Line     int
}

// Readme is the module root's README.md and its headings.
type Readme struct {
	Path     string
	Headings map[string]bool
}

var (
	bufVersionLine = regexp.MustCompile(`(?m)^BUF_VERSION\s*[?:]?=\s*(\S+)`)
	anyGenerated   = regexp.MustCompile(`^// Code generated .* DO NOT EDIT\.$`)
)

func readArtifacts(root string) (Artifacts, error) {
	var a Artifacts
	steps := []func(string) error{a.readBufGen, a.readSchemas, a.readDefaults, a.readSources, a.readGoMod, a.readBuf, a.readReadme}
	for _, step := range steps {
		if err := step(root); err != nil {
			return a, err
		}
	}
	return a, nil
}

func (a *Artifacts) readSchemas(root string) error {
	schemas, err := filepath.Glob(filepath.Join(root, "migrations", "*", "schema.sql"))
	if err != nil {
		return err
	}
	for _, file := range schemas {
		data, rel, err := readRel(root, file)
		if err != nil {
			return err
		}
		s := ParseSchema(rel, data)
		s.Database = path.Base(path.Dir(rel))
		a.Schemas = append(a.Schemas, s)
	}
	patches, err := filepath.Glob(filepath.Join(root, "migrations", "*", "patches", "*.sql"))
	if err != nil {
		return err
	}
	for _, file := range patches {
		data, rel, err := readRel(root, file)
		if err != nil {
			return err
		}
		p := ParsePatch(rel, data)
		p.Database = path.Base(path.Dir(path.Dir(rel)))
		a.Patches = append(a.Patches, p)
	}
	return nil
}

func (a *Artifacts) readDefaults(root string) error {
	files, err := filepath.Glob(filepath.Join(root, "configs", "*", "defaults.yml"))
	if err != nil {
		return err
	}
	for _, file := range files {
		data, rel, err := readRel(root, file)
		if err != nil {
			return err
		}
		c := ParseDefaults(rel, data)
		c.Entry = path.Base(path.Dir(rel))
		a.Defaults = append(a.Defaults, c)
	}
	return nil
}

func (a *Artifacts) readSources(dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	return fs.WalkDir(root.FS(), ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if rel != "." && skipDir(root, rel, d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		switch {
		case strings.HasSuffix(rel, ".proto"):
			data, err := root.ReadFile(rel)
			if err != nil {
				return err
			}
			a.Protos = append(a.Protos, ParseProto(rel, data))
		case a.inGenRoot(rel) && strings.HasSuffix(rel, ".go"):
			generated, err := hasGeneratedHeader(root, rel)
			if err != nil {
				return err
			}
			a.Gen = append(a.Gen, GenFile{Path: rel, Generated: generated})
		case strings.HasPrefix(rel, BusinessDir+"/") && strings.HasSuffix(rel, ".go") && !strings.HasSuffix(rel, "_test.go"):
			a.addBusinessDir(path.Dir(rel))
		}
		return nil
	})
}

func (a *Artifacts) addBusinessDir(dir string) {
	ctx, _, _ := strings.Cut(strings.TrimPrefix(dir, BusinessDir+"/"), "/")
	if dir == BusinessDir {
		return
	}
	if a.BusinessDirs == nil {
		a.BusinessDirs = map[string][]string{}
	}
	dirs := a.BusinessDirs[ctx]
	if i, found := slices.BinarySearch(dirs, dir); !found {
		a.BusinessDirs[ctx] = slices.Insert(dirs, i, dir)
	}
}

func skipDir(root *os.Root, rel, name string) bool {
	if strings.HasPrefix(name, ".") || name == "vendor" || name == "node_modules" || name == "testdata" {
		return true
	}
	_, err := root.Stat(path.Join(rel, "go.mod"))
	return err == nil
}

func hasGeneratedHeader(root *os.Root, rel string) (bool, error) {
	f, err := root.Open(rel)
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }()
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if anyGenerated.MatchString(line) {
			return true, nil
		}
		if strings.HasPrefix(line, "package ") {
			return false, nil
		}
	}
	return false, s.Err()
}

func (a *Artifacts) readGoMod(root string) error {
	gomod, err := ReadGoMod(root)
	a.GoMod = gomod
	return err
}

// ReadGoMod reads the go.mod at the module root; a missing file is an fs.ErrNotExist error.
func ReadGoMod(root string) (GoMod, error) {
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return GoMod{}, fmt.Errorf("read go.mod: %w", err)
	}
	f, err := modfile.ParseLax("go.mod", data, nil)
	if err != nil {
		return GoMod{}, fmt.Errorf("read go.mod: %w", err)
	}
	var gomod GoMod
	if f.Module != nil {
		gomod.Module = f.Module.Mod.Path
	}
	if f.Go != nil {
		gomod.Go = f.Go.Version
	}
	for _, r := range f.Require {
		gomod.Requires = append(gomod.Requires, Requirement{Path: r.Mod.Path, Version: r.Mod.Version, Indirect: r.Indirect, Line: r.Syntax.Start.Line})
	}
	return gomod, nil
}

func (a *Artifacts) readBuf(root string) error {
	if _, err := os.Stat(filepath.Join(root, "buf.yaml")); err == nil {
		a.BufYAML = "buf.yaml"
	}
	version, err := ReadBufVersion(root)
	a.BufVersion = version
	return err
}

// ReadBufVersion returns the BUF_VERSION the module root's Makefile pins, or "" when it pins none.
func ReadBufVersion(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, "Makefile"))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read Makefile: %w", err)
	}
	return BufVersionIn(data), nil
}

// BufVersionIn returns the BUF_VERSION a Makefile assigns with ?=, := or =, or "" when it assigns none.
func BufVersionIn(makefile []byte) string {
	if m := bufVersionLine.FindSubmatch(makefile); m != nil {
		return string(m[1])
	}
	return ""
}

func (a *Artifacts) readReadme(root string) error {
	data, err := os.ReadFile(filepath.Join(root, "README.md"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	a.Readme = &Readme{Path: "README.md", Headings: map[string]bool{}}
	fenced := false
	for _, line := range strings.Split(string(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))), "\n") {
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			fenced = !fenced
		}
		if fenced || !strings.HasPrefix(line, "#") {
			continue
		}
		if title, ok := strings.CutPrefix(strings.TrimLeft(line, "#"), " "); ok {
			a.Readme.Headings[strings.TrimSpace(title)] = true
		}
	}
	return nil
}

func (a Artifacts) capabilities() []Capability {
	var caps []Capability
	if len(a.Schemas) > 0 {
		caps = append(caps, CapSchema)
	}
	for _, s := range a.Schemas {
		if s.MySQL() {
			caps = append(caps, CapMySQL)
			break
		}
	}
	if a.BufYAML != "" || len(a.Protos) > 0 {
		caps = append(caps, CapLocalContracts)
	}
	return caps
}

func readRel(root, file string) ([]byte, string, error) {
	data, err := os.ReadFile(file)
	return data, relSlash(root, file), err
}

func relSlash(root, file string) string {
	rel, err := filepath.Rel(root, file)
	if err != nil {
		return filepath.ToSlash(file)
	}
	return filepath.ToSlash(rel)
}

// Position returns the position of a line in a module-relative file.
func (m *Model) Position(file string, line int) token.Position {
	return token.Position{Filename: filepath.Join(m.Root, filepath.FromSlash(file)), Line: line, Column: 1}
}

// Contexts returns the bounded contexts whose packages the run loaded, sorted.
func (m *Model) Contexts() []string {
	return sortedKeys(m.contexts)
}

// HasContext reports whether the service has the bounded context name: the run loaded a package of it, or internal/business holds its directory.
func (m *Model) HasContext(name string) bool {
	if m.contexts[name] {
		return true
	}
	info, err := os.Stat(filepath.Join(m.Root, "internal", "business", name))
	return err == nil && info.IsDir()
}

// PkgPackages returns the first path elements of the internal/pkg packages the run loaded, sorted.
func (m *Model) PkgPackages() []string {
	return sortedKeys(m.pkgs)
}

// PackageName returns the Go package name of a loaded or imported package, or its last path element when unknown.
func (m *Model) PackageName(importPath string) string {
	if name, ok := m.names[importPath]; ok {
		return name
	}
	return path.Base(importPath)
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

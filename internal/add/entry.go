package add

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/go-jimu/jimu/internal/usage"
	"golang.org/x/tools/go/ast/astutil"
)

// entry is the file of an entry package that lists the Fx modules before runtime.Lifecycle.
type entry struct {
	path  string
	src   []byte
	pkg   string
	taken map[string]bool
}

// findEntry returns the file in the entry directory that imports <module>/internal/pkg/runtime and lists its Lifecycle.
func findEntry(dir, entryDir, module string) (entry, error) {
	pkgPath := module + "/internal/pkg/runtime"
	files, err := filepath.Glob(filepath.Join(dir, filepath.FromSlash(entryDir), "*.go"))
	if err != nil {
		return entry{}, err
	}
	taken := map[string]bool{}
	var found *entry
	for _, name := range files {
		src, err := os.ReadFile(name) //nolint:gosec // A Go file of the service's entry package.
		if err != nil {
			return entry{}, err
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
		if err != nil {
			return entry{}, err
		}
		declared(file, taken)
		if strings.HasSuffix(name, "_test.go") || found != nil {
			continue
		}
		if local := importName(file, pkgPath); local != "" && lifecycle(file, local) != nil {
			found = &entry{path: path.Join(entryDir, filepath.Base(name)), src: src, pkg: local}
		}
	}
	if found == nil {
		return entry{}, usage.Wrap(fmt.Errorf("no file in %s imports %s and lists runtime.Lifecycle; the entry lists every Fx module before runtime.Lifecycle, so restore that list or pass another entry with --cmd", entryDir, pkgPath))
	}
	found.taken = taken
	return *found, nil
}

func declared(file *ast.File, taken map[string]bool) {
	for _, spec := range file.Imports {
		taken[localName(spec)] = true
	}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				taken[d.Name.Name] = true
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					taken[s.Name.Name] = true
				case *ast.ValueSpec:
					for _, n := range s.Names {
						taken[n.Name] = true
					}
				}
			}
		}
	}
}

func localName(spec *ast.ImportSpec) string {
	if spec.Name != nil {
		return spec.Name.Name
	}
	p, _ := strconv.Unquote(spec.Path.Value)
	base := path.Base(p)
	if len(base) > 1 && base[0] == 'v' && strings.Trim(base[1:], "0123456789") == "" {
		base = path.Base(path.Dir(p))
	}
	return base
}

func importName(file *ast.File, importPath string) string {
	for _, spec := range file.Imports {
		if p, _ := strconv.Unquote(spec.Path.Value); p == importPath {
			return localName(spec)
		}
	}
	return ""
}

func lifecycle(file *ast.File, local string) *ast.SelectorExpr {
	var found *ast.SelectorExpr
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && found == nil && sel.Sel.Name == "Lifecycle" {
			if x, ok := sel.X.(*ast.Ident); ok && x.Name == local {
				found = sel
			}
		}
		return found == nil
	})
	return found
}

// insertModule inserts <alias>.Module before runtime.Lifecycle byte for byte and imports the context, returning the new source and the alias.
func (e entry) insertModule(contextPath, name string) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, e.path, e.src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	if importName(file, contextPath) != "" {
		return nil, usage.Wrap(fmt.Errorf("%s already imports %s; the context is wired, so add a context under another name", e.path, contextPath))
	}
	alias, named := name, ""
	if e.taken[name] {
		alias = "business" + name
		named = alias
	}
	return e.rewrite([]insertion{e.beforeLifecycle(fset, file, []string{alias + ".Module"})}, map[string]string{contextPath: named})
}

// compose adds a capability to the entry: its imports, its fields at the end of Option and its modules before runtime.Lifecycle.
func (e entry) compose(imports, modules []string, fields string) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, e.path, e.src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	named := map[string]string{}
	for _, p := range imports {
		if importName(file, p) != "" {
			return nil, usage.Wrap(fmt.Errorf("%s already imports %s, whose package the service lacks; remove the import, then add the capability again", e.path, p))
		}
		if name := path.Base(p); e.taken[name] {
			return nil, usage.Wrap(fmt.Errorf("%s already uses the name %s, which the capability's package %s takes there; rename what holds it, such as with an import alias, then add the capability again", path.Dir(e.path), name, p))
		}
		named[p] = ""
	}
	insertions := []insertion{e.beforeLifecycle(fset, file, modules)}
	if fields != "" {
		closing := optionClosing(file)
		if !closing.IsValid() {
			return nil, usage.Wrap(fmt.Errorf("%s declares no type Option struct; the capability's configuration is a field of the entry's Option, so restore that struct or pass another entry with --cmd", e.path))
		}
		offset := fset.Position(closing).Offset
		lineStart := bytes.LastIndexByte(e.src[:offset], '\n') + 1
		if len(bytes.TrimSpace(e.src[lineStart:offset])) == 0 {
			insertions = append(insertions, insertion{lineStart, fields})
		} else {
			insertions = append(insertions, insertion{offset, "\n" + fields})
		}
	}
	return e.rewrite(insertions, named)
}

// insertion is text to put at a byte offset of the entry's source.
type insertion struct {
	at   int
	text string
}

// beforeLifecycle returns the insertion that lists names before runtime.Lifecycle, one per line when runtime.Lifecycle has its own line.
func (e entry) beforeLifecycle(fset *token.FileSet, file *ast.File, names []string) insertion {
	offset := fset.Position(lifecycle(file, e.pkg).Pos()).Offset
	lineStart := bytes.LastIndexByte(e.src[:offset], '\n') + 1
	indent := string(e.src[lineStart:offset])
	if strings.TrimSpace(indent) != "" {
		return insertion{offset, strings.Join(names, ", ") + ", "}
	}
	var lines strings.Builder
	for _, name := range names {
		lines.WriteString(indent + name + ",\n")
	}
	return insertion{lineStart, lines.String()}
}

// rewrite applies insertions to the entry's source, adds the imports, a path to its name or to "" for the default, and formats the result.
func (e entry) rewrite(insertions []insertion, imports map[string]string) ([]byte, error) {
	slices.SortFunc(insertions, func(a, b insertion) int { return b.at - a.at })
	src := e.src
	for _, in := range insertions {
		src = splice(src, in.at, in.text)
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, e.path, src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("insert into %s: %w", e.path, err)
	}
	for _, importPath := range slices.Sorted(maps.Keys(imports)) {
		if !astutil.AddNamedImport(fset, file, imports[importPath], importPath) {
			return nil, errors.New("import " + importPath + " into " + e.path)
		}
	}
	var out bytes.Buffer
	if err := format.Node(&out, fset, file); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// optionClosing returns the closing brace of the file's type Option struct, or token.NoPos without one.
func optionClosing(file *ast.File) token.Pos {
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gen.Specs {
			if t, ok := spec.(*ast.TypeSpec); ok && t.Name.Name == "Option" {
				if st, ok := t.Type.(*ast.StructType); ok {
					return st.Fields.Closing
				}
			}
		}
	}
	return token.NoPos
}

func splice(src []byte, at int, text string) []byte {
	out := make([]byte, 0, len(src)+len(text))
	out = append(out, src[:at]...)
	out = append(out, text...)
	return append(out, src[at:]...)
}

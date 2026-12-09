package add

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/go-jimu/jimu/internal/usage"
	"golang.org/x/tools/go/ast/astutil"
)

// entry is the file of an entry package that lists the Fx modules before pkg.Lifecycle.
type entry struct {
	path  string
	src   []byte
	pkg   string
	taken map[string]bool
}

// findEntry returns the file in the entry directory that imports <module>/internal/pkg and lists its Lifecycle.
func findEntry(dir, entryDir, module string) (entry, error) {
	pkgPath := module + "/internal/pkg"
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
		return entry{}, usage.Wrap(fmt.Errorf("no file in %s imports %s and lists pkg.Lifecycle; the entry lists every Fx module before pkg.Lifecycle, so restore that list or pass another entry with --cmd", entryDir, pkgPath))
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

// insertModule inserts <alias>.Module before pkg.Lifecycle byte for byte and imports the context, returning the new source and the alias.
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
	offset := fset.Position(lifecycle(file, e.pkg).Pos()).Offset
	lineStart := bytes.LastIndexByte(e.src[:offset], '\n') + 1
	indent := e.src[lineStart:offset]
	var src []byte
	if len(bytes.TrimSpace(indent)) == 0 {
		src = splice(e.src, lineStart, string(indent)+alias+".Module,\n")
	} else {
		src = splice(e.src, offset, alias+".Module, ")
	}
	fset = token.NewFileSet()
	file, err = parser.ParseFile(fset, e.path, src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("insert the module into %s: %w", e.path, err)
	}
	if !astutil.AddNamedImport(fset, file, named, contextPath) {
		return nil, errors.New("import " + contextPath + " into " + e.path)
	}
	var out bytes.Buffer
	if err := format.Node(&out, fset, file); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func splice(src []byte, at int, text string) []byte {
	out := make([]byte, 0, len(src)+len(text))
	out = append(out, src[:at]...)
	out = append(out, text...)
	return append(out, src[at:]...)
}

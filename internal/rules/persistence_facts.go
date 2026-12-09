package rules

import (
	"go/ast"
	"go/token"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

type persistenceFacts struct {
	pkg      string
	mappings []tableMapping
	dos      map[string][]doColumn
	sql      []sqlRef
}

type tableMapping struct {
	typ   string
	table string
	pos   token.Position
}

type doColumn struct {
	name string
	pos  token.Position
}

type sqlRef struct {
	table string
	pos   token.Position
}

var persistenceAnalyzer = &analysis.Analyzer{
	Name: "jimu_persistence_facts",
	Doc:  "Records TableName mappings, xorm-tagged DO columns and table names in constant SQL.",
	Run:  collectPersistence,
}

var (
	sqlStatementStart = regexp.MustCompile(`(?i)^\s*(select|insert|update|delete|replace|with)\b`)
	sqlTableRef       = regexp.MustCompile("(?i)\\b(?:from|join|into|update)\\s+`?([A-Za-z_][A-Za-z0-9_]*)`?")
	xormKeywords      = map[string]bool{
		"pk": true, "autoincr": true, "notnull": true, "null": true, "unique": true, "index": true, "created": true,
		"updated": true, "deleted": true, "version": true, "extends": true, "<-": true, "->": true, "default": true,
		"comment": true, "json": true, "jsonb": true, "-": true,
	}
)

func collectPersistence(pass *analysis.Pass) (any, error) {
	f := &persistenceFacts{pkg: pass.Pkg.Path(), dos: map[string][]doColumn{}}
	for _, file := range pass.Files {
		if strings.HasSuffix(pass.Fset.Position(file.Pos()).Filename, "_test.go") {
			continue
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				if m, ok := tableNameMapping(pass, n); ok {
					f.mappings = append(f.mappings, m)
				}
			case *ast.TypeSpec:
				if st, ok := n.Type.(*ast.StructType); ok {
					if cols := xormColumns(pass, st); len(cols) > 0 {
						f.dos[n.Name.Name] = cols
					}
				}
			case *ast.BasicLit:
				f.sql = append(f.sql, sqlTables(pass, n)...)
			}
			return true
		})
	}
	return f, nil
}

func tableNameMapping(pass *analysis.Pass, fd *ast.FuncDecl) (tableMapping, bool) {
	if fd.Name.Name != "TableName" || fd.Recv == nil || len(fd.Recv.List) != 1 || fd.Body == nil || len(fd.Body.List) != 1 {
		return tableMapping{}, false
	}
	ret, ok := fd.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return tableMapping{}, false
	}
	lit, ok := ret.Results[0].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return tableMapping{}, false
	}
	table, err := strconv.Unquote(lit.Value)
	if err != nil {
		return tableMapping{}, false
	}
	return tableMapping{typ: receiverName(fd.Recv.List[0].Type), table: table, pos: pass.Fset.Position(fd.Name.Pos())}, true
}

func receiverName(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.StarExpr:
		return receiverName(e.X)
	case *ast.IndexExpr:
		return receiverName(e.X)
	case *ast.Ident:
		return e.Name
	}
	return ""
}

func xormColumns(pass *analysis.Pass, st *ast.StructType) []doColumn {
	var cols []doColumn
	for _, field := range st.Fields.List {
		if field.Tag == nil {
			continue
		}
		raw, err := strconv.Unquote(field.Tag.Value)
		if err != nil {
			continue
		}
		tag, ok := reflect.StructTag(raw).Lookup("xorm")
		if !ok {
			continue
		}
		name, ok := xormColumn(tag, field.Names)
		if ok {
			cols = append(cols, doColumn{name: name, pos: pass.Fset.Position(field.Tag.Pos())})
		}
	}
	return cols
}

func xormColumn(tag string, names []*ast.Ident) (string, bool) {
	fields := strings.Fields(tag)
	if strings.TrimSpace(tag) == "-" || containsWord(fields, "extends") {
		return "", false
	}
	for _, f := range fields {
		if len(f) > 2 && strings.HasPrefix(f, "'") && strings.HasSuffix(f, "'") {
			return strings.Trim(f, "'"), true
		}
	}
	for _, f := range fields {
		if !xormKeywords[strings.ToLower(f)] && !strings.ContainsAny(f, "()'") && strings.ToLower(f) == f {
			return f, true
		}
	}
	if len(names) == 1 {
		return snake(names[0].Name), true
	}
	return "", false
}

func containsWord(words []string, w string) bool {
	for _, x := range words {
		if strings.EqualFold(x, w) {
			return true
		}
	}
	return false
}

func snake(name string) string {
	var b strings.Builder
	for i, r := range name {
		upper := r >= 'A' && r <= 'Z'
		if upper && i > 0 {
			prev := rune(name[i-1])
			nextLower := i+1 < len(name) && name[i+1] >= 'a' && name[i+1] <= 'z'
			if prev >= 'a' && prev <= 'z' || prev >= '0' && prev <= '9' || nextLower && prev >= 'A' && prev <= 'Z' {
				b.WriteByte('_')
			}
		}
		if upper {
			r += 'a' - 'A'
		}
		b.WriteRune(r)
	}
	return b.String()
}

func sqlTables(pass *analysis.Pass, lit *ast.BasicLit) []sqlRef {
	if lit.Kind != token.STRING {
		return nil
	}
	s, err := strconv.Unquote(lit.Value)
	if err != nil || !sqlStatementStart.MatchString(s) {
		return nil
	}
	var refs []sqlRef
	for _, m := range sqlTableRef.FindAllStringSubmatch(s, -1) {
		refs = append(refs, sqlRef{table: m[1], pos: pass.Fset.Position(lit.Pos())})
	}
	return refs
}

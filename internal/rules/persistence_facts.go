package rules

import (
	"go/ast"
	"go/token"
	"go/types"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

type persistenceFacts struct {
	Pkg      string
	Mappings []tableMapping
	DOs      map[string][]doColumn
	SQL      []sqlRef
}

type tableMapping struct {
	Type  string
	Table string
	Pos   token.Position
}

type doColumn struct {
	Name string
	Pos  token.Position
}

type sqlRef struct {
	Table string
	Pos   token.Position
}

var persistenceAnalyzer = &analysis.Analyzer{
	Name:       "jimu_persistence_facts",
	Doc:        "Records TableName mappings, xorm-tagged DO columns and table names in constant SQL.",
	Run:        collectPersistence,
	ResultType: reflect.TypeFor[*persistenceFacts](),
}

var (
	sqlStatementStart = regexp.MustCompile(`(?i)^\s*(select|insert|update|delete|replace|with)\b`)
	sqlTableRef       = regexp.MustCompile("(?i)\\b(?:from|join|into|update)\\s+[`\"]?([A-Za-z_][A-Za-z0-9_]*)[`\"]?")
	xormKeywords      = map[string]bool{
		"pk": true, "autoincr": true, "notnull": true, "null": true, "unique": true, "index": true, "created": true,
		"updated": true, "deleted": true, "version": true, "extends": true, "<-": true, "->": true, "default": true,
		"comment": true, "-": true, "not": true, "utc": true, "local": true, "cache": true, "nocache": true, "unsigned": true,
	}
	xormTypes = map[string]bool{
		"bit": true, "tinyint": true, "smallint": true, "mediumint": true, "int": true, "integer": true, "bigint": true,
		"enum": true, "set": true, "char": true, "varchar": true, "varchar2": true, "nchar": true, "nvarchar": true,
		"tinytext": true, "text": true, "ntext": true, "clob": true, "mediumtext": true, "longtext": true, "uuid": true,
		"uniqueidentifier": true, "sysname": true, "date": true, "datetime": true, "smalldatetime": true, "time": true,
		"timestamp": true, "timestampz": true, "year": true, "decimal": true, "numeric": true, "money": true,
		"smallmoney": true, "real": true, "float": true, "double": true, "binary": true, "varbinary": true,
		"tinyblob": true, "blob": true, "mediumblob": true, "longblob": true, "bytea": true, "bool": true, "boolean": true,
		"serial": true, "bigserial": true, "json": true, "jsonb": true, "xml": true, "array": true,
	}
)

func collectPersistence(pass *analysis.Pass) (any, error) {
	f := &persistenceFacts{Pkg: pass.Pkg.Path(), DOs: map[string][]doColumn{}}
	for _, file := range pass.Files {
		if strings.HasSuffix(pass.Fset.Position(file.Pos()).Filename, "_test.go") {
			continue
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				if m, ok := tableNameMapping(pass, n); ok {
					f.Mappings = append(f.Mappings, m)
				}
			case *ast.TypeSpec:
				if st, ok := n.Type.(*ast.StructType); ok {
					if cols := xormColumns(pass, st); len(cols) > 0 {
						f.DOs[n.Name.Name] = cols
					}
				}
			case *ast.BinaryExpr:
				if n.Op == token.ADD && pass.TypesInfo != nil {
					if s, ok := constString(pass, n); ok {
						f.SQL = append(f.SQL, sqlTablesFromString(pass, n.Pos(), s)...)
						return false
					}
				}
			case *ast.BasicLit:
				f.SQL = append(f.SQL, sqlTables(pass, n)...)
			case *ast.CallExpr:
				f.SQL = append(f.SQL, sqlBuilderTables(pass, n)...)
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
	return tableMapping{Type: ReceiverName(fd.Recv.List[0].Type), Table: table, Pos: pass.Fset.Position(fd.Name.Pos())}, true
}

// ReceiverName returns the type name of a method receiver, through pointers and type parameters.
func ReceiverName(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.StarExpr:
		return ReceiverName(e.X)
	case *ast.IndexExpr:
		return ReceiverName(e.X)
	case *ast.IndexListExpr:
		return ReceiverName(e.X)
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
			cols = append(cols, doColumn{Name: name, Pos: pass.Fset.Position(field.Tag.Pos())})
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
		if !xormKeywords[f] && !xormTypes[f] && !strings.ContainsAny(f, "()'") && strings.ToLower(f) == f {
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
	if err != nil {
		return nil
	}
	return sqlTablesFromString(pass, lit.Pos(), s)
}

func sqlTablesFromString(pass *analysis.Pass, pos token.Pos, s string) []sqlRef {
	if !sqlStatementStart.MatchString(s) {
		return nil
	}
	var refs []sqlRef
	for _, m := range sqlTableRef.FindAllStringSubmatch(s, -1) {
		refs = append(refs, sqlRef{Table: m[1], Pos: pass.Fset.Position(pos)})
	}
	return refs
}

const sqlBuilderPackage = "github.com/huandu/go-sqlbuilder"

func sqlBuilderTables(pass *analysis.Pass, call *ast.CallExpr) []sqlRef {
	if pass.TypesInfo == nil {
		return nil
	}
	fn, ok := calleeOf(pass.TypesInfo, call).(*types.Func)
	if !ok || fn.Pkg() == nil || fn.Pkg().Path() != sqlBuilderPackage {
		return nil
	}
	var refs []sqlRef
	for _, arg := range sqlBuilderTableArgs(fn, call.Args) {
		raw, ok := constString(pass, arg)
		if !ok {
			continue
		}
		if table := sqlBuilderTableName(raw); table != "" {
			refs = append(refs, sqlRef{Table: table, Pos: pass.Fset.Position(arg.Pos())})
		}
	}
	return refs
}

func sqlBuilderTableArgs(fn *types.Func, args []ast.Expr) []ast.Expr {
	switch fn.Name() {
	case "From", "DeleteFrom":
		return args
	case "Update":
		if n := namedTypeOf(recvType(fn)); n != nil && n.Obj().Name() == "Struct" {
			return firstArg(args)
		}
		return args
	case "JoinWithOption":
		if len(args) > 1 {
			return args[1:2]
		}
		return nil
	case "Join", "InsertInto", "InsertIgnoreInto", "ReplaceInto",
		"SelectFrom", "SelectFromForTag", "UpdateForTag",
		"InsertIntoForTag", "InsertIgnoreIntoForTag", "ReplaceIntoForTag":
		return firstArg(args)
	}
	return nil
}

func firstArg(args []ast.Expr) []ast.Expr {
	if len(args) == 0 {
		return nil
	}
	return args[:1]
}

func sqlBuilderTableName(raw string) string {
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return ""
	}
	name := fields[0]
	if _, after, ok := strings.Cut(name, "."); ok {
		name = after
	}
	return strings.Trim(name, "`\"")
}

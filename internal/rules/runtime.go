package rules

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

var serverHardeningFields = []string{"ReadHeaderTimeout", "IdleTimeout", "MaxHeaderBytes"}

var connectServerHardening = Rule{
	ID:          "runtime/connect-server-hardening",
	Checks:      "`http.Server` sets `ReadHeaderTimeout`, `IdleTimeout`, `MaxHeaderBytes`; `otelconnect` wraps the logging carrier interceptor",
	Severity:    SeverityError,
	Stage:       StageExperimental,
	Mechanism:   MechCustom,
	Cost:        CostTypes,
	Scope:       ScopePackage,
	Engineering: true,
	Analyzer:    customRule("runtime/connect-server-hardening", "The RPC server is bounded and traced outermost.", checkServerHardening),
}

func checkServerHardening(pass *analysis.Pass, _ *project.Model, _ project.Role) {
	if pass.TypesInfo == nil {
		return
	}
	otelPath := ""
	if s, ok := project.LookupSymbol("otelconnect.NewServerInterceptor"); ok {
		otelPath = s.Path
	}
	for _, f := range productionFiles(pass) {
		traced := map[types.Object]bool{}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CompositeLit:
				checkHTTPServer(pass, n)
			case *ast.AssignStmt:
				if len(n.Rhs) == 1 && isPkgFuncCall(pass.TypesInfo, n.Rhs[0], otelPath) {
					if id, ok := n.Lhs[0].(*ast.Ident); ok {
						traced[objectOfIdent(pass.TypesInfo, id)] = true
					}
				}
			case *ast.CallExpr:
				checkInterceptorOrder(pass, n, traced, otelPath)
			}
			return true
		})
	}
}

func checkHTTPServer(pass *analysis.Pass, lit *ast.CompositeLit) {
	n := namedTypeOf(pass.TypesInfo.TypeOf(lit))
	if n == nil || n.Obj().Pkg() == nil || n.Obj().Pkg().Path() != "net/http" || n.Obj().Name() != "Server" {
		return
	}
	var missing []string
	for _, field := range serverHardeningFields {
		if !hasKey(lit, field) {
			missing = append(missing, field)
		}
	}
	if len(missing) > 0 {
		reportAt(pass, lit.Pos(), "http.Server leaves "+strings.Join(missing, ", ")+" unset", Guidance{
			Design: "The server bounds every connection with ReadHeaderTimeout, IdleTimeout and MaxHeaderBytes",
			Change: "Set " + strings.Join(missing, ", ") + ", as the generated internal/pkg/connectrpc does",
		})
	}
}

func isPkgFuncCall(info *types.Info, e ast.Expr, pkgPath string) bool {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok || pkgPath == "" {
		return false
	}
	fn, ok := calleeOf(info, call).(*types.Func)
	return ok && fn.Pkg() != nil && fn.Pkg().Path() == pkgPath
}

func objectOfIdent(info *types.Info, id *ast.Ident) types.Object {
	if obj := info.Defs[id]; obj != nil {
		return obj
	}
	return info.Uses[id]
}

func checkInterceptorOrder(pass *analysis.Pass, call *ast.CallExpr, traced map[types.Object]bool, otelPath string) {
	fn, ok := calleeOf(pass.TypesInfo, call).(*types.Func)
	if !ok || fn.Pkg() == nil || !strings.HasPrefix(fn.Pkg().Path(), "connectrpc.com/connect") {
		return
	}
	for i, arg := range call.Args {
		isOtel := isPkgFuncCall(pass.TypesInfo, arg, otelPath)
		if id, ok := ast.Unparen(arg).(*ast.Ident); ok && traced[pass.TypesInfo.Uses[id]] {
			isOtel = true
		}
		if isOtel && i > 0 {
			reportAt(pass, arg.Pos(), "the otelconnect interceptor runs inside "+types.ExprString(call.Args[0]), Guidance{
				Design: "The otelconnect interceptor comes first, so the carrier's access log carries the span's trace_id and span_id",
				Change: "List the otelconnect interceptor before the other interceptors",
			})
		}
	}
}

var noLogFullOption = Rule{
	ID:          "runtime/no-log-full-option",
	Checks:      "the entry logs chosen `Option` fields one by one, keeping the whole `Option` struct out of logs",
	Severity:    SeverityError,
	Stage:       StageExperimental,
	Mechanism:   MechCustom,
	Cost:        CostTypes,
	Scope:       ScopePackage,
	Engineering: true,
	Analyzer:    customRule("runtime/no-log-full-option", "The entry logs settings field by field.", checkFullOptionLogs),
}

var printPackages = map[string]bool{"log/slog": true, "log": true, "fmt": true}

func checkFullOptionLogs(pass *analysis.Pass, _ *project.Model, role project.Role) {
	if role.Area != project.AreaCmd || pass.TypesInfo == nil {
		return
	}
	for _, f := range productionFiles(pass) {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			fn, ok := calleeOf(pass.TypesInfo, call).(*types.Func)
			if !ok || fn.Pkg() == nil || !printPackages[fn.Pkg().Path()] || (fn.Pkg().Path() == "fmt" && !strings.HasPrefix(fn.Name(), "Print")) {
				return true
			}
			for _, arg := range call.Args {
				if isOptionType(pass.Pkg, pass.TypesInfo.TypeOf(arg)) {
					reportAt(pass, arg.Pos(), "the entry logs the whole "+types.TypeString(pass.TypesInfo.TypeOf(arg), types.RelativeTo(pass.Pkg))+" struct", Guidance{
						Design: "The entry logs the settings an operator needs as single fields, so DSNs, passwords and tokens in Option stay out of logs",
						Change: "Log the specific fields with slog attributes",
					})
				}
			}
			return true
		})
	}
}

func isOptionType(pkg *types.Package, t types.Type) bool {
	n := namedTypeOf(t)
	if n == nil || n.Obj().Pkg() != pkg || n.Obj().Name() != "Option" {
		return false
	}
	_, ok := n.Underlying().(*types.Struct)
	return ok
}

var sqlShapes = []struct {
	pattern *regexp.Regexp
	found   string
	change  string
}{
	{regexp.MustCompile(`(?is)\bselect\s+(distinct\s+)?\*`), "SELECT *", "Name the columns the query reads"},
	{regexp.MustCompile("(?is)^\\s*insert\\s+(ignore\\s+)?into\\s+[\\w.`\"]+\\s+values"), "an INSERT without a column list", "List the columns before VALUES"},
	{regexp.MustCompile(`(?is)^\s*(update|delete)\b.*\bjoin\b`), "an UPDATE or DELETE with JOIN", "Select the target IDs first, then update or delete by primary key"},
	{regexp.MustCompile(`(?is)^\s*(update|delete)\b.*\blimit\b`), "an UPDATE or DELETE with LIMIT", "Select the target IDs first, then update or delete by primary key"},
	{regexp.MustCompile(`(?is)\blike\s+'%`), "a LIKE with a leading wildcard", "Match a prefix (LIKE 'abc%') or use a search index"},
}

var sqlStatement = regexp.MustCompile(`(?is)^\s*(select|insert|update|delete|with)\b`)

var sqlQueryShape = Rule{
	ID:          "sql/query-shape",
	Checks:      "SQL literals name their columns, list `INSERT` columns, update and delete by key without `JOIN` or `LIMIT`, and match `LIKE` by prefix",
	Severity:    SeverityWarning,
	Stage:       StageExperimental,
	Mechanism:   MechCustom,
	Cost:        CostSyntax,
	When:        []project.Capability{project.CapSchema},
	Scope:       ScopePackage,
	Engineering: true,
	Analyzer:    customRule("sql/query-shape", "SQL literals keep an index-friendly, explicit shape.", checkSQLShape),
}

func checkSQLShape(pass *analysis.Pass, _ *project.Model, _ project.Role) {
	for _, f := range productionFiles(pass) {
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			sql, ok := stringLit(lit)
			if !ok || !sqlStatement.MatchString(sql) {
				return true
			}
			for _, shape := range sqlShapes {
				if shape.pattern.MatchString(sql) {
					reportAt(pass, lit.Pos(), "the SQL literal uses "+shape.found, Guidance{
						Design: "SQL names its columns and reaches rows through indexes, so schema changes and table growth keep queries correct and fast",
						Change: shape.change,
					})
				}
			}
			return true
		})
	}
}

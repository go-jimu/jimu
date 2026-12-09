package rules

import (
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

var lifecycleMethods = map[string]bool{"Start": true, "Close": true, "Shutdown": true}

var portNoLifecycleMethods = Rule{
	ID:        "ddd/port-no-lifecycle-methods",
	Checks:    "domain and application ports name business capabilities; `Start`, `Close` and `Shutdown` belong to the runtime in `internal/pkg`",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer:  customRule("ddd/port-no-lifecycle-methods", "Ports carry business capabilities only.", checkPortLifecycle),
}

func checkPortLifecycle(pass *analysis.Pass, _ *project.Model, role project.Role) {
	if (role.Layer != project.LayerDomain && role.Layer != project.LayerApplication) || pass.TypesInfo == nil {
		return
	}
	for _, ts := range typeSpecs(productionFiles(pass)) {
		obj := pass.TypesInfo.Defs[ts.Name]
		if obj == nil {
			continue
		}
		iface, ok := obj.Type().Underlying().(*types.Interface)
		if !ok {
			continue
		}
		for i := range iface.NumMethods() {
			method := iface.Method(i)
			if !lifecycleMethods[method.Name()] {
				continue
			}
			pos := method.Pos()
			if pos < ts.Pos() || pos > ts.End() {
				pos = ts.Name.Pos()
			}
			reportAt(pass, pos, "port "+ts.Name.Name+" declares "+method.Name(), Guidance{
				Design:    "The port mixes a runtime concern into a business capability",
				Principle: "ports name what the business needs, and the runtime in internal/pkg owns starting and stopping",
				Change:    "Keep " + ts.Name.Name + " to its business methods and register the adapter's lifecycle in internal/pkg (pkg.Contribute or an fx hook)",
			})
		}
	}
}

func typeSpecs(files []*ast.File) []*ast.TypeSpec {
	var out []*ast.TypeSpec
	for _, f := range files {
		for _, d := range f.Decls {
			if gd, ok := d.(*ast.GenDecl); ok && gd.Tok == token.TYPE {
				for _, spec := range gd.Specs {
					out = append(out, spec.(*ast.TypeSpec))
				}
			}
		}
	}
	return out
}

var outcomeUnknownBeforeCancel = Rule{
	ID:        "ddd/outcome-unknown-before-cancel",
	Checks:    "connectrpc error mapping matches `transaction.ErrOutcomeUnknown` before `context.Canceled`/`DeadlineExceeded`",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapTransaction},
	Scope:     ScopePackage,
	Analyzer:  customRule("ddd/outcome-unknown-before-cancel", "An unknown commit outcome is matched before a context end.", checkOutcomeOrder),
}

func checkOutcomeOrder(pass *analysis.Pass, _ *project.Model, role project.Role) {
	if role.Layer != project.LayerTransport || role.Sub != "connectrpc" || pass.TypesInfo == nil {
		return
	}
	for _, fd := range funcDecls(productionFiles(pass)) {
		outcome := token.NoPos
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			for _, target := range matchedErrors(pass.TypesInfo, n) {
				switch {
				case isSymbol(target, "transaction.ErrOutcomeUnknown", "idempotency.ErrOutcomeUnknown"):
					if !outcome.IsValid() {
						outcome = n.Pos()
					}
				case target.Pkg() != nil && target.Pkg().Path() == "context" && (target.Name() == "Canceled" || target.Name() == "DeadlineExceeded"):
					if !outcome.IsValid() {
						reportAt(pass, n.Pos(), fd.Name.Name+" matches context."+target.Name()+" before transaction.ErrOutcomeUnknown", Guidance{
							Design:    "A commit canceled at its end may have committed, and this mapping reports it to the caller as a plain cancellation",
							Principle: "a transaction's outcome crosses the boundary as it is, known or unknown",
							Change:    "Match transaction.ErrOutcomeUnknown ahead of the context." + target.Name() + " case, so the caller learns to check before retrying",
						})
					}
				}
			}
			return true
		})
	}
}

func matchedErrors(info *types.Info, n ast.Node) []types.Object {
	var exprs []ast.Expr
	switch n := n.(type) {
	case *ast.CallExpr:
		if fn, ok := calleeOf(info, n).(*types.Func); ok && fn.Pkg() != nil && fn.Pkg().Path() == "errors" && fn.Name() == "Is" && len(n.Args) == 2 {
			exprs = append(exprs, n.Args[1])
		}
	case *ast.BinaryExpr:
		if n.Op == token.EQL {
			exprs = append(exprs, n.X, n.Y)
		}
	}
	var out []types.Object
	for _, e := range exprs {
		var id *ast.Ident
		switch e := ast.Unparen(e).(type) {
		case *ast.Ident:
			id = e
		case *ast.SelectorExpr:
			id = e.Sel
		}
		if id != nil {
			if v, ok := info.Uses[id].(*types.Var); ok {
				out = append(out, v)
			}
		}
	}
	return out
}

var interfaceCompileAssertion = Rule{
	ID:        "ddd/interface-compile-assertion",
	Checks:    "infrastructure adapters and connectrpc handlers assert `var _ Port = (*impl)(nil)` and `New*` returns the interface",
	Severity:  SeverityWarning,
	Stage:     StageExperimental,
	Mechanism: MechCustom,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer:  customRule("ddd/interface-compile-assertion", "Adapters assert the port they implement.", checkCompileAssertions),
}

func checkCompileAssertions(pass *analysis.Pass, _ *project.Model, role project.Role) {
	if role.Layer != project.LayerInfrastructure && (role.Layer != project.LayerTransport || role.Sub != "connectrpc") {
		return
	}
	files := productionFiles(pass)
	structs := map[string]bool{}
	for _, ts := range typeSpecs(files) {
		if _, ok := ts.Type.(*ast.StructType); ok {
			structs[ts.Name.Name] = true
		}
	}
	asserted := assertedTypes(files)
	for _, fd := range funcDecls(files) {
		if fd.Recv != nil || !strings.HasPrefix(fd.Name.Name, "New") || fd.Type.Results == nil || len(fd.Type.Results.List) == 0 {
			continue
		}
		if name := localTypeName(fd.Type.Results.List[0].Type); structs[name] {
			reportAt(pass, fd.Name.Pos(), fd.Name.Name+" returns the concrete type "+name, Guidance{
				Design:    "The constructor hands out the adapter itself, so callers can bypass the port it implements",
				Principle: "an adapter is reached only through the port it implements",
				Change:    "Return the port interface from " + fd.Name.Name + " and assert it with var _ Port = (*" + name + ")(nil) next to " + name + ", as the generated adapters do",
			})
			continue
		}
		for _, name := range returnedLiterals(fd) {
			if structs[name] && !asserted[name] {
				reportAt(pass, fd.Name.Pos(), fd.Name.Name+" returns "+name+", which has no compile-time assertion of its port", Guidance{
					Design:    "The adapter's tie to its port is implicit, so a port change surfaces only where the adapter is wired",
					Principle: "an adapter states the port it implements",
					Change:    "Add var _ Port = (*" + name + ")(nil) next to " + name + ", naming the interface " + fd.Name.Name + " returns, as the generated adapters do",
				})
			}
		}
	}
}

func assertedTypes(files []*ast.File) map[string]bool {
	out := map[string]bool{}
	for _, f := range files {
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				continue
			}
			for _, spec := range gd.Specs {
				vs := spec.(*ast.ValueSpec)
				for i, name := range vs.Names {
					if name.Name == "_" && i < len(vs.Values) {
						out[assertedName(vs.Values[i])] = true
					}
				}
			}
		}
	}
	return out
}

func assertedName(e ast.Expr) string {
	switch e := ast.Unparen(e).(type) {
	case *ast.CallExpr:
		if id, ok := e.Fun.(*ast.Ident); ok && id.Name == "new" && len(e.Args) == 1 {
			return localTypeName(e.Args[0])
		}
		return localTypeName(e.Fun)
	case *ast.UnaryExpr:
		return assertedName(e.X)
	case *ast.CompositeLit:
		return localTypeName(e.Type)
	}
	return ""
}

func localTypeName(e ast.Expr) string {
	switch e := ast.Unparen(e).(type) {
	case *ast.StarExpr:
		return localTypeName(e.X)
	case *ast.Ident:
		return e.Name
	}
	return ""
}

func returnedLiterals(fd *ast.FuncDecl) []string {
	seen := map[string]bool{}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncLit); ok {
			return false
		}
		if ret, ok := n.(*ast.ReturnStmt); ok && len(ret.Results) > 0 {
			if name := assertedName(ret.Results[0]); name != "" {
				seen[name] = true
			}
		}
		return true
	})
	var out []string
	for name := range seen {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

var noWrapperForAdoptedContracts = Rule{
	ID:        "ddd/no-wrapper-for-adopted-contracts",
	Checks:    "code depends on `transaction.Transactor`, `message.Publisher` and `task.Enqueuer` directly rather than on a local interface restating them",
	Severity:  SeverityWarning,
	Stage:     StageExperimental,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer:  customRule("ddd/no-wrapper-for-adopted-contracts", "Adopted contracts are used as they are.", checkAdoptedWrappers),
}

var adoptedContracts = map[string]string{
	"Within(context.Context, func(context.Context) error) error":                                                                   "transaction.Transactor",
	"Publish(context.Context, github.com/go-jimu/components/message.Message) error":                                                "message.Publisher",
	"Enqueue(context.Context, github.com/go-jimu/components/task.Task, ...github.com/go-jimu/components/task.EnqueueOption) error": "task.Enqueuer",
}

func checkAdoptedWrappers(pass *analysis.Pass, _ *project.Model, _ project.Role) {
	if pass.TypesInfo == nil {
		return
	}
	for _, ts := range typeSpecs(productionFiles(pass)) {
		obj := pass.TypesInfo.Defs[ts.Name]
		if obj == nil {
			continue
		}
		iface, ok := obj.Type().Underlying().(*types.Interface)
		if !ok || iface.NumMethods() != 1 {
			continue
		}
		if adopted, ok := adoptedContracts[methodKey(iface.Method(0))]; ok {
			reportAt(pass, ts.Name.Pos(), ts.Name.Name+" restates "+adopted, Guidance{
				Design:    "The interface " + ts.Name.Name + " duplicates a contract the service adopted from components",
				Principle: "an adopted component contract already is the port, shared by every context",
				Change:    "Depend on " + adopted + " directly and delete " + ts.Name.Name,
			})
		}
	}
}

func methodKey(f *types.Func) string {
	sig := f.Signature()
	qual := func(p *types.Package) string { return p.Path() }
	var params []string
	for i := range sig.Params().Len() {
		t := sig.Params().At(i).Type()
		if sig.Variadic() && i == sig.Params().Len()-1 {
			params = append(params, "..."+types.TypeString(t.(*types.Slice).Elem(), qual))
			continue
		}
		params = append(params, types.TypeString(t, qual))
	}
	var results []string
	for i := range sig.Results().Len() {
		results = append(results, types.TypeString(sig.Results().At(i).Type(), qual))
	}
	key := f.Name() + "(" + strings.Join(params, ", ") + ")"
	switch len(results) {
	case 0:
	case 1:
		key += " " + results[0]
	default:
		key += " (" + strings.Join(results, ", ") + ")"
	}
	return key
}

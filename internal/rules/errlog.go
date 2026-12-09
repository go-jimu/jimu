package rules

import (
	"go/ast"
	"go/constant"
	"go/types"
	"strings"
	"unicode"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ssa"

	"github.com/go-jimu/jimu/internal/project"
)

var oopsAtOrigin = Rule{
	ID:        "err/oops-at-origin",
	Kind:      KindStyle,
	Checks:    "an error becomes an `oops` error once, where it starts: an error a library outside the module and go-jimu creates (`errors.New`, `fmt.Errorf` without `%w`, `ctx.Err()`, a decoder's error) is wrapped where the module first takes it over; errors returned by the module's own functions and go-jimu components, errors combined with `fmt.Errorf` `%w` or `errors.Join`, and the error a method returns from the same-named method it delegates to (a `Read` over an `io.Reader`, so `io.EOF` stays comparable) pass up unchanged; test support packages are exempt",
	Severity:  SeverityWarning,
	Mechanism: MechCustom,
	Cost:      CostSSA,
	Scope:     ScopePackage,
	Analyzer:  ssaRule("err/oops-at-origin", "Errors are wrapped once, at their origin.", checkDoubleWrap),
}

func checkDoubleWrap(pass *analysis.Pass, m *project.Model, _ project.Role) {
	s := ssaOf(pass)
	if s == nil {
		return
	}
	rep := newReporter(pass)
	for _, fn := range s.SrcFuncs {
		eachCall(fn, func(call ssa.CallInstruction) {
			wrap := calleeFunc(call.Common())
			if !isSymbol(wrap, "oops.Wrap", "oops.Wrapf", "oops.OopsErrorBuilder.Wrap", "oops.OopsErrorBuilder.Wrapf") {
				return
			}
			origin := errorOrigin(firstError(call.Common().Args))
			if origin == nil || !returnsWrapped(m, s.Pkg, origin, 0) {
				return
			}
			rep.report(call.Pos(), callName(wrap)+" wraps the error "+callName(origin)+" already returns", Guidance{
				Design: "An error becomes an oops error once, where it starts, and passes up unchanged from there",
				Change: "Return the error as it is, and add any context with oops.With where " + callName(origin) + " creates it",
			})
		})
		checkTakenOver(m, rep, fn)
	}
}

func checkTakenOver(m *project.Model, rep *reporter, fn *ssa.Function) {
	if isTestSupport(fn.Pkg.Pkg) || fn.Signature.Results().Len() == 0 || !isErrorType(fn.Signature.Results().At(fn.Signature.Results().Len()-1).Type()) {
		return
	}
	for _, b := range fn.Blocks {
		ret, ok := b.Instrs[len(b.Instrs)-1].(*ssa.Return)
		if !ok || len(ret.Results) == 0 {
			continue
		}
		for _, origin := range externalOrigins(m, fn, ret.Results[len(ret.Results)-1], map[ssa.Value]bool{}) {
			rep.report(ret.Pos(), fn.Name()+" returns the error "+callName(origin)+" returns without oops", Guidance{
				Design: "An error from outside the module becomes an oops error where the module takes it over, so it carries a stack trace and context from that point",
				Change: "Wrap it once with oops.Wrap, or oops.With(...).Wrap to add context, before returning it",
			})
		}
	}
}

func goJimu(path string) bool {
	return path == "github.com/samber/oops" || strings.HasPrefix(path, "github.com/go-jimu/")
}

func externalOrigins(m *project.Model, fn *ssa.Function, v ssa.Value, seen map[ssa.Value]bool) []*types.Func {
	if seen[v] {
		return nil
	}
	seen[v] = true
	if phi, ok := v.(*ssa.Phi); ok {
		var out []*types.Func
		for _, e := range phi.Edges {
			out = append(out, externalOrigins(m, fn, e, seen)...)
		}
		return out
	}
	origin := errorOrigin(v)
	if origin == nil || origin.Pkg() == nil || inModule(m, origin.Pkg().Path()) || goJimu(origin.Pkg().Path()) || delegates(fn, origin) || origin.Name() == "Unwrap" || combinesErrors(origin, v) {
		return nil
	}
	return []*types.Func{origin}
}

// delegates reports whether fn is a method returning the error of origin, the method of the same name on what fn wraps.
func delegates(fn *ssa.Function, origin *types.Func) bool {
	return fn.Signature.Recv() != nil && origin.Signature().Recv() != nil && origin.Name() == fn.Name()
}

func combinesErrors(origin *types.Func, v ssa.Value) bool {
	switch origin.Pkg().Path() + "." + origin.Name() {
	case "errors.Join":
		return true
	case "fmt.Errorf":
		call, ok := v.(*ssa.Call)
		if !ok || len(call.Call.Args) == 0 {
			return false
		}
		format, ok := call.Call.Args[0].(*ssa.Const)
		return ok && format.Value != nil && format.Value.Kind() == constant.String && strings.Contains(constant.StringVal(format.Value), "%w")
	}
	return false
}

func returnsWrapped(m *project.Model, pkg *ssa.Package, f *types.Func, depth int) bool {
	if f.Pkg() == nil || !inModule(m, f.Pkg().Path()) || m.Role(f.Pkg().Path()).Area == project.AreaGen {
		return f.Pkg() != nil && f.Pkg().Path() == "github.com/samber/oops"
	}
	if f.Pkg() != pkg.Pkg {
		return true
	}
	fn := pkg.Prog.FuncValue(f)
	if fn == nil || fn.Blocks == nil || depth > 3 {
		return true
	}
	for _, b := range fn.Blocks {
		if ret, ok := b.Instrs[len(b.Instrs)-1].(*ssa.Return); ok && len(ret.Results) > 0 {
			if !wrappedValue(m, pkg, ret.Results[len(ret.Results)-1], depth) {
				return false
			}
		}
	}
	return true
}

func wrappedValue(m *project.Model, pkg *ssa.Package, v ssa.Value, depth int) bool {
	switch v := v.(type) {
	case *ssa.Const:
		return v.IsNil()
	case *ssa.Phi:
		for _, e := range v.Edges {
			if !wrappedValue(m, pkg, e, depth) {
				return false
			}
		}
		return true
	case *ssa.Extract, *ssa.Call:
		origin := errorOrigin(v)
		return origin != nil && returnsWrapped(m, pkg, origin, depth+1)
	}
	return false
}

func firstError(args []ssa.Value) ssa.Value {
	for _, a := range args {
		if isErrorType(a.Type()) {
			return a
		}
	}
	return nil
}

func isErrorType(t types.Type) bool {
	return types.Identical(t, types.Universe.Lookup("error").Type())
}

func errorOrigin(v ssa.Value) *types.Func {
	switch v := v.(type) {
	case *ssa.Extract:
		return errorOrigin(v.Tuple)
	case *ssa.Call:
		return calleeFunc(&v.Call)
	}
	return nil
}

var piiWords = []string{"password", "passwd", "secret", "credential", "token", "dsn", "authorization", "cookie", "email", "phone", "apikey", "privatekey"}

func sensitiveKey(key string) bool {
	norm := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, key)
	if strings.Contains(norm, "pagetoken") {
		return false
	}
	for _, w := range piiWords {
		if strings.Contains(norm, w) {
			return true
		}
	}
	return false
}

var noPIIInLogsOrOops = Rule{
	ID:        "log/no-pii-in-logs-or-oops",
	Kind:      KindStyle,
	Checks:    "`slog`, logger and `oops.With` keys name identifiers and outcomes, leaving secrets and PII (`password`, `token`, `dsn`, `authorization`, `email`, ...) out",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer:  customRule("log/no-pii-in-logs-or-oops", "Logs and error context carry no secrets.", checkPIIKeys),
}

var slogAttrs = map[string]bool{"String": true, "Int": true, "Int64": true, "Uint64": true, "Float64": true, "Bool": true, "Time": true, "Duration": true, "Any": true, "Group": true}

var logMethods = map[string]int{
	"Debug": 1, "Info": 1, "Warn": 1, "Error": 1,
	"DebugContext": 2, "InfoContext": 2, "WarnContext": 2, "ErrorContext": 2,
	"Log": 3, "With": 0,
}

func checkPIIKeys(pass *analysis.Pass, _ *project.Model, _ project.Role) {
	for _, f := range productionFiles(pass) {
		imports := importNames(f)
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			for _, key := range logKeys(imports, call) {
				if s, ok := stringLit(key); ok && sensitiveKey(s) {
					reportAt(pass, key.Pos(), "log or error context key "+strings.TrimSpace(s)+" names sensitive data", Guidance{
						Design: "Log records and oops context carry identifiers and outcomes, such as user_id and status, that are safe to store and share",
						Change: "Log the record's ID instead of " + s + ", or leave the value out",
					})
				}
			}
			return true
		})
	}
}

func logKeys(imports map[string]string, call *ast.CallExpr) []ast.Expr {
	p, name, isPkg := selectorOf(imports, call.Fun)
	switch {
	case isPkg && p == "log/slog" && slogAttrs[name] && len(call.Args) > 0:
		return call.Args[:1]
	case isPkg && p == "log/slog" && name != "LogAttrs":
		if start, ok := logMethods[name]; ok && name != "With" {
			return kvKeys(imports, call.Args, start)
		}
	case isPkg && p == "github.com/samber/oops" && name == "With":
		return kvKeys(imports, call.Args, 0)
	case isPkg && p == "github.com/go-jimu/components/logging" && name == "ErrorAttr" && len(call.Args) > 0:
		return call.Args[:1]
	case !isPkg:
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
			if start, ok := logMethods[sel.Sel.Name]; ok {
				return kvKeys(imports, call.Args, start)
			}
		}
	}
	return nil
}

func kvKeys(imports map[string]string, args []ast.Expr, start int) []ast.Expr {
	var keys []ast.Expr
	for i := start; i < len(args); i++ {
		if call, ok := ast.Unparen(args[i]).(*ast.CallExpr); ok {
			if _, _, isPkg := selectorOf(imports, call.Fun); isPkg {
				continue
			}
		}
		keys = append(keys, args[i])
		i++
	}
	return keys
}

var noLogAndReturn = Rule{
	ID:        "log/no-log-and-return-or-silent-drop",
	Kind:      KindStyle,
	Checks:    "a function returning an error leaves logging to its caller; best-effort handlers that swallow an error log it",
	Severity:  SeverityWarning,
	Mechanism: MechCustom,
	Cost:      CostSSA,
	Scope:     ScopePackage,
	Analyzer:  ssaRule("log/no-log-and-return-or-silent-drop", "Each error is logged exactly once.", checkLogAndReturn),
}

func checkLogAndReturn(pass *analysis.Pass, _ *project.Model, _ project.Role) {
	s := ssaOf(pass)
	if s == nil {
		return
	}
	rep := newReporter(pass)
	for _, fn := range s.SrcFuncs {
		if fnReturnsError(fn) {
			eachCall(fn, func(call ssa.CallInstruction) {
				if !isLogCall(calleeFunc(call.Common())) {
					return
				}
				for _, e := range loggedErrors(call.Common().Args) {
					if flowsToReturn(e) {
						rep.report(call.Pos(), "the error is logged and also returned", Guidance{
							Design: "An error is logged once, by the code that handles it, usually the transport adapter or runtime at the top",
							Change: "Return the error and let the caller that handles it log it",
						})
					}
				}
			})
		}
		eachCall(fn, func(call ssa.CallInstruction) {
			if !isSymbol(calleeFunc(call.Common()), "event.Bind") || len(call.Common().Args) < 2 {
				return
			}
			if handler := handlerBody(call.Common().Args[1]); handler != nil {
				reportDroppedErrors(rep, handler)
			}
		})
	}
}

func fnReturnsError(fn *ssa.Function) bool {
	res := fn.Signature.Results()
	return res.Len() > 0 && isErrorType(res.At(res.Len()-1).Type())
}

func isLogCall(f *types.Func) bool {
	if f == nil || f.Pkg() == nil || f.Pkg().Path() != "log/slog" {
		return false
	}
	_, ok := logMethods[f.Name()]
	return (ok || f.Name() == "LogAttrs") && f.Name() != "With"
}

func loggedErrors(args []ssa.Value) []ssa.Value {
	var out []ssa.Value
	var visit func(ssa.Value, int)
	visit = func(v ssa.Value, depth int) {
		switch v := v.(type) {
		case *ssa.MakeInterface:
			visit(v.X, depth)
		case *ssa.Slice:
			if alloc, ok := v.X.(*ssa.Alloc); ok && depth < 2 {
				for _, ref := range *alloc.Referrers() {
					if ia, ok := ref.(*ssa.IndexAddr); ok {
						for _, r := range *ia.Referrers() {
							if st, ok := r.(*ssa.Store); ok {
								visit(st.Val, depth+1)
							}
						}
					}
				}
			}
		case *ssa.Call:
			if f := calleeFunc(&v.Call); f != nil && (isSymbol(f, "logging.Error") || (f.Pkg() != nil && f.Pkg().Path() == "log/slog" && f.Name() == "Any")) && depth < 2 {
				for _, a := range v.Call.Args {
					visit(a, depth+1)
				}
				return
			}
			if isErrorType(v.Type()) {
				out = append(out, v)
			}
		default:
			if isErrorType(v.Type()) {
				out = append(out, v)
			}
		}
	}
	for _, a := range args {
		visit(a, 0)
	}
	return out
}

func flowsToReturn(e ssa.Value) bool {
	for _, ref := range *e.Referrers() {
		switch ref := ref.(type) {
		case *ssa.Return:
			return true
		case *ssa.Call:
			if ref.Referrers() != nil {
				for _, r := range *ref.Referrers() {
					if _, ok := r.(*ssa.Return); ok {
						return true
					}
				}
			}
		}
	}
	return false
}

func handlerBody(v ssa.Value) *ssa.Function {
	fn, _ := funcValue(v)
	if fn == nil || fn.Synthetic == "" {
		return fn
	}
	var target *ssa.Function
	eachCall(fn, func(call ssa.CallInstruction) {
		if callee := call.Common().StaticCallee(); callee != nil {
			target = callee
		}
	})
	return target
}

func reportDroppedErrors(rep *reporter, fn *ssa.Function) {
	for _, b := range fn.Blocks {
		for _, instr := range b.Instrs {
			v, ok := instr.(ssa.Value)
			if !ok || !isErrorType(v.Type()) || usedBeyondNilCheck(v) {
				continue
			}
			pos := instr.Pos()
			if ex, ok := v.(*ssa.Extract); ok {
				pos = ex.Tuple.Pos()
			}
			if _, isCall := v.(*ssa.Call); !isCall {
				if _, isExtract := v.(*ssa.Extract); !isExtract {
					continue
				}
			}
			rep.report(pos, "the best-effort handler "+fn.Name()+" drops this error", Guidance{
				Design: "A best-effort handler that gives up on an error logs it with logging.Error, so the failure stays visible",
				Change: "Log the error with the handler's logger and logging.Error(err)",
			})
		}
	}
}

func usedBeyondNilCheck(v ssa.Value) bool {
	refs := v.Referrers()
	if refs == nil {
		return false
	}
	for _, ref := range *refs {
		if _, ok := ref.(*ssa.BinOp); !ok {
			return true
		}
	}
	return false
}

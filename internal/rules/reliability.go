package rules

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

var eventValidateReceiver = Rule{
	ID:        "outbox/event-validate-receiver",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: project.ComponentsModule + "/event/outbox"},
	Checks:    "value-type events implementing `Validate() error` use a value receiver",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapEvent},
	Scope:     ScopePackage,
	Analyzer:  customRule("outbox/event-validate-receiver", "Value events validate through a value receiver.", checkEventValidateReceiver),
}

func checkEventValidateReceiver(pass *analysis.Pass, _ *project.Model, _ project.Role) {
	eventIface := importedInterface(pass.Pkg, "event.Event")
	if eventIface == nil || pass.TypesInfo == nil {
		return
	}
	for _, fd := range funcDecls(productionFiles(pass)) {
		if fd.Recv == nil || fd.Name.Name != "Validate" {
			continue
		}
		fn, ok := pass.TypesInfo.Defs[fd.Name].(*types.Func)
		if !ok {
			continue
		}
		ptr, isPtr := fn.Signature().Recv().Type().(*types.Pointer)
		if !isPtr || !types.Implements(ptr.Elem(), eventIface) {
			continue
		}
		name := typeName(ptr.Elem())
		reportAt(pass, fd.Name.Pos(), "event "+name+" implements Validate on a pointer receiver", Guidance{
			Design: "The event value lacks the Validate method its pointer has, so the outbox stores it unvalidated",
			Change: "Change the receiver of " + name + ".Validate to the value type",
		})
	}
}

func importedInterface(pkg *types.Package, symbol string) *types.Interface {
	s, ok := project.LookupSymbol(symbol)
	if !ok {
		return nil
	}
	for _, imp := range pkg.Imports() {
		if imp.Path() != s.Path {
			continue
		}
		if obj := imp.Scope().Lookup(s.Name); obj != nil {
			iface, _ := obj.Type().Underlying().(*types.Interface)
			return iface
		}
	}
	return nil
}

var publishPureTranslation = Rule{
	ID:        "outbox/publish-pure-translation",
	Kind:      KindDesign,
	Checks:    "`publish.Bind` translators read the event alone, leaving `time.Now()` out, and set `OccurredAt` and `Payload`",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapOutbox},
	Scope:     ScopePackage,
	Analyzer:  customRule("outbox/publish-pure-translation", "Publish translators are pure functions of the event.", checkPureTranslation),
}

func checkPureTranslation(pass *analysis.Pass, _ *project.Model, _ project.Role) {
	if pass.TypesInfo == nil {
		return
	}
	files := productionFiles(pass)
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || !isSymbol(calleeOf(pass.TypesInfo, call), "publish.Bind") || len(call.Args) < 4 {
				return true
			}
			if body := funcBody(pass, files, call.Args[3]); body != nil {
				checkTranslator(pass, body)
			}
			return true
		})
	}
}

func checkTranslator(pass *analysis.Pass, body *ast.BlockStmt) {
	g := Guidance{
		Design:    "The translator reads state beyond the event, so a retry can publish a different message",
		Principle: "publication translates a Domain Event into the published language from the event alone",
		Change:    "Take OccurredAt, Payload and every other field from the event, and add what the message needs to the event itself",
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			if fn, ok := calleeOf(pass.TypesInfo, n).(*types.Func); ok && fn.Pkg() != nil && fn.Pkg().Path() == "time" && fn.Name() == "Now" {
				reportAt(pass, n.Pos(), "the publish.Bind translator calls time.Now()", g)
			}
		case *ast.CompositeLit:
			if !isNamedSymbol(pass.TypesInfo.TypeOf(n), "publish.Outgoing") {
				return true
			}
			for _, field := range outgoingRequired {
				if !hasKey(n, field.name) {
					reportAt(pass, n.Pos(), "the publish.Bind translator leaves Outgoing."+field.name+" unset", field.guidance)
				}
			}
		}
		return true
	})
}

var outgoingRequired = []struct {
	name     string
	guidance Guidance
}{
	{"Payload", Guidance{
		Design:    "Publishing fails the record on a nil Payload, so the event stays unpublished until a fixed translator is deployed",
		Principle: "the published message carries the published contract translated from its Domain Event",
		Change:    "Set Payload to the contract message built from the event's fields",
	}},
	{"OccurredAt", Guidance{
		Design:    "Publishing fails the record on a zero OccurredAt, so the event stays unpublished until a fixed translator is deployed",
		Principle: "the published message carries the time its Domain Event occurred",
		Change:    "Set OccurredAt from the time the event records",
	}},
}

func hasKey(lit *ast.CompositeLit, key string) bool {
	for _, elt := range lit.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			if id, ok := kv.Key.(*ast.Ident); ok && id.Name == key {
				return true
			}
		}
	}
	return false
}

func funcBody(pass *analysis.Pass, files []*ast.File, expr ast.Expr) *ast.BlockStmt {
	if lit, ok := ast.Unparen(expr).(*ast.FuncLit); ok {
		return lit.Body
	}
	fn, ok := referencedFunc(pass.TypesInfo, expr)
	if !ok {
		return nil
	}
	for _, fd := range funcDecls(files) {
		if pass.TypesInfo.Defs[fd.Name] == fn {
			return fd.Body
		}
	}
	return nil
}

var secretFieldName = regexp.MustCompile(`(?i)(password|passwd|secret|token|credential)`)

var fingerprintNoSecret = Rule{
	ID:        "idempotency/fingerprint-no-secret",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: project.ComponentsModule + "/idempotency", Symbol: "Fingerprint"},
	Checks:    "`idempotency.Fingerprint` arguments carry request fields other than secrets (`Password`, `Secret`, `Token`, `Credential`)",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapIdempotency},
	Scope:     ScopePackage,
	Analyzer:  customRule("idempotency/fingerprint-no-secret", "Fingerprints leave secrets out.", checkFingerprintSecrets),
}

func checkFingerprintSecrets(pass *analysis.Pass, _ *project.Model, _ project.Role) {
	if pass.TypesInfo == nil {
		return
	}
	for _, f := range productionFiles(pass) {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || !isSymbol(calleeOf(pass.TypesInfo, call), "idempotency.Fingerprint") || len(call.Args) != 1 {
				return true
			}
			for _, field := range secretFields(pass.TypesInfo.TypeOf(call.Args[0]), 0) {
				reportAt(pass, call.Args[0].Pos(), "the idempotency fingerprint includes "+field, Guidance{
					Design: "The fingerprint is stored with the idempotency record, so the secret persists in the database for its retention",
					Change: "Fingerprint a struct of the request's non-secret fields",
				})
			}
			return true
		})
	}
}

func secretFields(t types.Type, depth int) []string {
	if t == nil || depth > 2 {
		return nil
	}
	if p, ok := t.Underlying().(*types.Pointer); ok {
		t = p.Elem()
	}
	st, ok := t.Underlying().(*types.Struct)
	if !ok {
		return nil
	}
	var out []string
	for i := range st.NumFields() {
		field := st.Field(i)
		if secretFieldName.MatchString(field.Name()) {
			out = append(out, field.Name())
		}
		out = append(out, secretFields(field.Type(), depth+1)...)
	}
	return out
}

var middlewareOrder = Rule{
	ID:        "async/middleware-order",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: project.ComponentsModule + "/task", Symbol: "Chain"},
	Checks:    "in `task.Chain`, `task.ChainFunc`, `task.WithMiddleware` and `[]task.Middleware` literals, `Logging` and `Observing` come before `Recover`; the rule covers tasks alone, as the Kafka consumer recovers a Message Handler's panic itself",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapTasks},
	Scope:     ScopePackage,
	Analyzer:  customRule("async/middleware-order", "Logging and observing wrap recovery.", checkMiddlewareOrder),
}

func checkMiddlewareOrder(pass *analysis.Pass, _ *project.Model, _ project.Role) {
	if pass.TypesInfo == nil {
		return
	}
	for _, f := range productionFiles(pass) {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				switch callee := calleeOf(pass.TypesInfo, n); {
				case isSymbol(callee, "task.Chain", "task.ChainFunc") && len(n.Args) > 1:
					reportInsideRecover(pass, n.Args[1:])
				case isSymbol(callee, "task.WithMiddleware"):
					reportInsideRecover(pass, n.Args)
				}
			case *ast.CompositeLit:
				if isTaskMiddlewareSlice(pass.TypesInfo.TypeOf(n)) {
					reportInsideRecover(pass, n.Elts)
				}
			}
			return true
		})
	}
}

func reportInsideRecover(pass *analysis.Pass, middleware []ast.Expr) {
	recovered := false
	for _, mw := range middleware {
		inner, ok := ast.Unparen(mw).(*ast.CallExpr)
		if !ok {
			continue
		}
		switch c := calleeOf(pass.TypesInfo, inner); {
		case isSymbol(c, "task.Recover"):
			recovered = true
		case recovered && isSymbol(c, "task.Logging", "task.Observing"):
			reportAt(pass, mw.Pos(), callName(c.(*types.Func))+" runs inside task.Recover", Guidance{
				Design: "The first middleware is the outermost, so with Recover ahead of Logging and Observing a recovered panic reaches neither the log nor the trace",
				Change: "Put " + callName(c.(*types.Func)) + " ahead of task.Recover()",
			})
		}
	}
}

func isTaskMiddlewareSlice(t types.Type) bool {
	if t == nil {
		return false
	}
	slice, ok := types.Unalias(t).Underlying().(*types.Slice)
	if !ok {
		return false
	}
	elem := namedTypeOf(slice.Elem())
	return elem != nil && elem.Obj().Name() == "Middleware" && elem.Obj().Pkg() != nil &&
		elem.Obj().Pkg().Path() == project.ComponentsModule+"/task"
}

var retryPredicateSafety = Rule{
	ID:        "retry/predicate-safety",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: project.ComponentsModule + "/retry", Symbol: "Do"},
	Checks:    "`retry.Do`/`DoValue` get `WithIf` or `WithErrors` naming the transient errors; `transaction.ErrOutcomeUnknown` and always-true predicates stay out",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapRetry},
	Scope:     ScopePackage,
	Analyzer:  customRule("retry/predicate-safety", "Retries name the errors they retry.", checkRetryPredicates),
}

func checkRetryPredicates(pass *analysis.Pass, _ *project.Model, _ project.Role) {
	if pass.TypesInfo == nil {
		return
	}
	g := Guidance{
		Design: "A retry without a predicate repeats every error, including an unknown commit outcome, so a committed write can run twice",
		Change: "Pass retry.WithErrors with the transient errors, or a WithIf predicate that matches them",
	}
	for _, f := range productionFiles(pass) {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || !isSymbol(calleeOf(pass.TypesInfo, call), "retry.Do", "retry.DoValue") || call.Ellipsis.IsValid() {
				return true
			}
			selective := false
			for _, opt := range call.Args[min(2, len(call.Args)):] {
				inner, ok := ast.Unparen(opt).(*ast.CallExpr)
				if !ok {
					continue
				}
				switch c := calleeOf(pass.TypesInfo, inner); {
				case isSymbol(c, "retry.WithErrors"):
					selective = true
					for _, target := range inner.Args {
						if isSymbol(objectOf(pass.TypesInfo, target), "transaction.ErrOutcomeUnknown", "idempotency.ErrOutcomeUnknown") {
							reportAt(pass, target.Pos(), "retry.WithErrors retries transaction.ErrOutcomeUnknown", g)
						}
					}
				case isSymbol(c, "retry.WithIf"):
					selective = true
					if len(inner.Args) == 1 && alwaysTrue(pass.TypesInfo, inner.Args[0]) {
						reportAt(pass, inner.Pos(), "retry.WithIf gets a predicate that is always true", g)
					}
				}
			}
			if !selective {
				reportAt(pass, call.Pos(), callName(calleeOf(pass.TypesInfo, call).(*types.Func))+" retries every error", g)
			}
			return true
		})
	}
}

func objectOf(info *types.Info, e ast.Expr) types.Object {
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		return info.Uses[e]
	case *ast.SelectorExpr:
		return info.Uses[e.Sel]
	}
	return nil
}

// alwaysTrue reports whether a WithIf predicate returns true or compares its error with nil, both true for every error retry passes it.
func alwaysTrue(info *types.Info, e ast.Expr) bool {
	lit, ok := ast.Unparen(e).(*ast.FuncLit)
	if !ok || len(lit.Body.List) != 1 {
		return false
	}
	ret, ok := lit.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return false
	}
	switch r := ast.Unparen(ret.Results[0]).(type) {
	case *ast.Ident:
		return r.Name == "true"
	case *ast.BinaryExpr:
		return r.Op == token.NEQ && (isParamNotNil(info, lit, r.X, r.Y) || isParamNotNil(info, lit, r.Y, r.X))
	}
	return false
}

// isParamNotNil reports whether operand is the predicate's only parameter and other is nil.
func isParamNotNil(info *types.Info, lit *ast.FuncLit, operand, other ast.Expr) bool {
	param, ok := ast.Unparen(operand).(*ast.Ident)
	if !ok || info.Uses[param] == nil {
		return false
	}
	if _, isNil := objectOf(info, other).(*types.Nil); !isNil {
		return false
	}
	params := lit.Type.Params.List
	return len(params) == 1 && len(params[0].Names) == 1 && info.Uses[param] == info.Defs[params[0].Names[0]]
}

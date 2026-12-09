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

var eventValidateReceiver = Rule{
	ID:        "outbox/event-validate-receiver",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: project.ComponentsModule + "/event", Symbol: "Event"},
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
			for _, field := range []string{"Payload", "OccurredAt"} {
				if !hasKey(n, field) {
					reportAt(pass, n.Pos(), "the publish.Bind translator leaves Outgoing."+field+" unset", g)
				}
			}
		}
		return true
	})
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
	Checks:    "in `task.Chain`/`message.Chain`, `Logging` and `Observing` wrap `Recover`",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapMessaging, project.CapTasks},
	Scope:     ScopePackage,
	Analyzer:  customRule("async/middleware-order", "Logging and observing wrap recovery.", checkMiddlewareOrder),
}

func checkMiddlewareOrder(pass *analysis.Pass, _ *project.Model, _ project.Role) {
	if pass.TypesInfo == nil {
		return
	}
	for _, f := range productionFiles(pass) {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			callee := calleeOf(pass.TypesInfo, call)
			var mws []ast.Expr
			switch {
			case isSymbol(callee, "task.Chain", "message.Chain", "task.ChainFunc") && len(call.Args) > 1:
				mws = call.Args[1:]
			case isSymbol(callee, "task.WithMiddleware", "message.WithMiddleware"):
				mws = call.Args
			default:
				return true
			}
			recovered := false
			for _, mw := range mws {
				inner, ok := ast.Unparen(mw).(*ast.CallExpr)
				if !ok {
					continue
				}
				switch c := calleeOf(pass.TypesInfo, inner); {
				case isSymbol(c, "task.Recover"):
					recovered = true
				case recovered && isSymbol(c, "task.Logging", "task.Observing", "message.Logging", "message.Observing"):
					reportAt(pass, mw.Pos(), callName(c.(*types.Func))+" runs inside task.Recover", Guidance{
						Design: "The first middleware is the outermost, so with Recover ahead of Logging and Observing a recovered panic reaches neither the log nor the trace",
						Change: "Put " + callName(c.(*types.Func)) + " ahead of task.Recover()",
					})
				}
			}
			return true
		})
	}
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
					if len(inner.Args) == 1 && alwaysTrue(inner.Args[0]) {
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

func alwaysTrue(e ast.Expr) bool {
	lit, ok := ast.Unparen(e).(*ast.FuncLit)
	if !ok || len(lit.Body.List) != 1 {
		return false
	}
	ret, ok := lit.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return false
	}
	id, ok := ast.Unparen(ret.Results[0]).(*ast.Ident)
	return ok && id.Name == "true"
}

var fsmLabel = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`)

const fsmPrinciple = "an aggregate's lifecycle is a domain rule, defined once next to the aggregate"

var fsmContractRules = Rule{
	ID:        "fsm/contract-rules",
	Kind:      KindDesign,
	Checks:    "state machines are frozen with `fsm.MustFreeze` in package variables; labels are `<agg>.<state>`; transitions are defined outside infrastructure",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapFSM},
	Scope:     ScopePackage,
	Analyzer:  customRule("fsm/contract-rules", "State machines are frozen package values with qualified labels.", checkFSM),
}

func checkFSM(pass *analysis.Pass, _ *project.Model, role project.Role) {
	if pass.TypesInfo == nil {
		return
	}
	rep := newReporter(pass)
	for _, f := range productionFiles(pass) {
		packageLevel := packageVarRanges(f)
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				checkFSMCall(pass, rep, role, n, packageLevel)
			case *ast.BasicLit:
				if n.Kind != token.STRING || !isNamedSymbol(pass.TypesInfo.TypeOf(n), "fsm.StateLabel") {
					return true
				}
				if label := strings.Trim(n.Value, "\"`"); !fsmLabel.MatchString(label) {
					rep.report(n.Pos(), "state label "+n.Value+" lacks its aggregate prefix", Guidance{
						Design:    "The state name is detached from its aggregate, so stored states and logs lose their owner",
						Principle: fsmPrinciple,
						Change:    "Rename the label to <aggregate>." + strings.ToLower(label),
					})
				}
			}
			return true
		})
	}
}

func checkFSMCall(pass *analysis.Pass, rep *reporter, role project.Role, call *ast.CallExpr, packageLevel [][2]token.Pos) {
	callee := calleeOf(pass.TypesInfo, call)
	switch {
	case isSymbol(callee, "fsm.MustFreeze") && !inRanges(packageLevel, call.Pos()):
		rep.report(call.Pos(), "fsm.MustFreeze runs inside a function", Guidance{
			Design:    "The state machine is rebuilt per call, so the lifecycle rule exists in many copies",
			Principle: fsmPrinciple,
			Change:    "Declare var <agg>Machine = fsm.MustFreeze(new<Agg>Machine()) at package level in domain",
		})
	case isSymbol(callee, "fsm.StateMachine.AddTransition", "fsm.StateMachine.RegisterStateBuilder") && role.Layer == project.LayerInfrastructure:
		rep.report(call.Pos(), "infrastructure defines state machine transitions", Guidance{
			Design:    "An adapter decides the aggregate's lifecycle, so the domain rule sits in infrastructure",
			Principle: fsmPrinciple,
			Change:    "Define the states and transitions in the aggregate's domain package and let infrastructure persist the state",
		})
	}
}

func packageVarRanges(f *ast.File) [][2]token.Pos {
	var out [][2]token.Pos
	for _, d := range f.Decls {
		if gd, ok := d.(*ast.GenDecl); ok && gd.Tok == token.VAR {
			out = append(out, [2]token.Pos{gd.Pos(), gd.End()})
		}
	}
	return out
}

func inRanges(ranges [][2]token.Pos, pos token.Pos) bool {
	for _, r := range ranges {
		if pos >= r[0] && pos < r[1] {
			return true
		}
	}
	return false
}

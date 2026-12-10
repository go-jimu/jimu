package rules

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

var fsmMustFreeze = Rule{
	ID:        "fsm/must-freeze",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: project.ComponentsModule + "/fsm", Symbol: "MustFreeze"},
	Checks:    "state machines are frozen with `fsm.MustFreeze` once, as the package initialises, in package-level variables; a function literal's body runs later, on each call",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapFSM},
	Scope:     ScopePackage,
	Analyzer:  customRule("fsm/must-freeze", "State machines are frozen in package-level variables.", checkFSMFreeze),
}

func checkFSMFreeze(pass *analysis.Pass, _ *project.Model, _ project.Role) {
	if pass.TypesInfo == nil {
		return
	}
	for _, f := range productionFiles(pass) {
		packageLevel, deferred := packageVarRanges(f), deferredFuncLitRanges(f)
		ast.Inspect(f, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok && isSymbol(calleeOf(pass.TypesInfo, call), "fsm.MustFreeze") && (!inRanges(packageLevel, call.Pos()) || inRanges(deferred, call.Pos())) {
				reportAt(pass, call.Pos(), "fsm.MustFreeze runs inside a function", Guidance{
					Design: "The machine is checked on each call, so a broken definition panics at its first use in a request instead of when the package loads",
					Change: "Declare var <agg>Machine = fsm.MustFreeze(new<Agg>Machine()) at package level, in the package that defines its transitions",
				})
			}
			return true
		})
	}
}

var fsmLabel = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`)

var fsmStateLabelFormat = Rule{
	ID:        "fsm/state-label-format",
	Kind:      KindStyle,
	Checks:    "string constants that become an `fsm.StateLabel`, literals and untyped or `string` constants alike, read `<aggregate>.<state>` in lowercase snake_case, such as `order.paid`",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapFSM},
	Scope:     ScopePackage,
	Analyzer:  customRule("fsm/state-label-format", "State labels carry their aggregate prefix.", checkFSMLabels),
}

func checkFSMLabels(pass *analysis.Pass, _ *project.Model, _ project.Role) {
	if pass.TypesInfo == nil {
		return
	}
	seen := map[*types.Const]bool{}
	for _, f := range productionFiles(pass) {
		ast.Inspect(f, func(n ast.Node) bool {
			e, ok := n.(ast.Expr)
			if !ok {
				return true
			}
			tv := pass.TypesInfo.Types[e]
			if tv.Value == nil || tv.Value.Kind() != constant.String || !isNamedSymbol(tv.Type, "fsm.StateLabel") {
				return true
			}
			pos, origin := labelOrigin(pass, e, seen)
			if label := constant.StringVal(tv.Value); origin && !fsmLabel.MatchString(label) {
				found, g := labelFinding(strconv.Quote(label), label)
				reportAt(pass, pos, found, g)
			}
			return true
		})
	}
}

// labelOrigin reports where the constant label e first becomes an fsm.StateLabel: a literal, a constant of another type at its declaration in this package or else at its first use, or a conversion of such a constant.
func labelOrigin(pass *analysis.Pass, e ast.Expr, seen map[*types.Const]bool) (token.Pos, bool) {
	switch e := e.(type) {
	case *ast.BasicLit:
		return e.Pos(), true
	case *ast.Ident, *ast.SelectorExpr:
		c, ok := pass.TypesInfo.Uses[identOf(e)].(*types.Const)
		if !ok || isNamedSymbol(c.Type(), "fsm.StateLabel") || seen[c] {
			return token.NoPos, false
		}
		seen[c] = true
		if c.Pkg() == pass.Pkg {
			return c.Pos(), true
		}
		return e.Pos(), true
	case *ast.CallExpr:
		if len(e.Args) == 1 && pass.TypesInfo.Types[e.Fun].IsType() && !isNamedSymbol(pass.TypesInfo.TypeOf(e.Args[0]), "fsm.StateLabel") {
			return e.Pos(), true
		}
	}
	return token.NoPos, false
}

func identOf(e ast.Expr) *ast.Ident {
	if sel, ok := e.(*ast.SelectorExpr); ok {
		return sel.Sel
	}
	id, _ := e.(*ast.Ident)
	return id
}

// labelFinding describes how label, written as lit, departs from <aggregate>.<state> and the label to rename it to.
func labelFinding(lit, label string) (string, Guidance) {
	aggregate, state, prefixed := strings.Cut(label, ".")
	if !prefixed {
		return "state label " + lit + " lacks its aggregate prefix", Guidance{
			Design: "State labels read <aggregate>.<state>, so a stored state or a log line names the aggregate it belongs to",
			Change: "Rename the label to <aggregate>." + toSnake(label),
		}
	}
	target := "<aggregate>.<state> in lowercase snake_case"
	if renamed := toSnake(aggregate) + "." + toSnake(state); fsmLabel.MatchString(renamed) {
		target = renamed
	}
	return "state label " + lit + " departs from lowercase snake_case", Guidance{
		Design: "State labels read <aggregate>.<state> in lowercase snake_case, so stored states and log lines compare as one spelling",
		Change: "Rename the label to " + target,
	}
}

var fsmTransitionsOutsideInfra = Rule{
	ID:        "fsm/transitions-outside-infra",
	Kind:      KindDesign,
	Checks:    "state machine transitions (`AddTransition`, `RegisterStateBuilder`) are defined outside infrastructure, next to the aggregate",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapFSM},
	Scope:     ScopePackage,
	Analyzer:  customRule("fsm/transitions-outside-infra", "State machine transitions are defined next to the aggregate.", checkFSMTransitions),
}

func checkFSMTransitions(pass *analysis.Pass, _ *project.Model, role project.Role) {
	if pass.TypesInfo == nil || role.Layer != project.LayerInfrastructure {
		return
	}
	for _, f := range productionFiles(pass) {
		ast.Inspect(f, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok && isSymbol(calleeOf(pass.TypesInfo, call), "fsm.StateMachine.AddTransition", "fsm.StateMachine.RegisterStateBuilder") {
				reportAt(pass, call.Pos(), "infrastructure defines state machine transitions", Guidance{
					Design:    "An adapter decides the aggregate's lifecycle, so the domain rule sits in infrastructure",
					Principle: "an aggregate's lifecycle is a domain rule, defined once next to the aggregate",
					Change:    "Define the states and transitions in the aggregate's domain package and let infrastructure persist the state",
				})
			}
			return true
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

// deferredFuncLitRanges spans the bodies of f's function literals that run later than where they are written, so every literal except one called in place.
func deferredFuncLitRanges(f *ast.File) [][2]token.Pos {
	called := map[*ast.FuncLit]bool{}
	var out [][2]token.Pos
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			if lit, ok := ast.Unparen(n.Fun).(*ast.FuncLit); ok {
				called[lit] = true
			}
		case *ast.FuncLit:
			if !called[n] {
				out = append(out, [2]token.Pos{n.Body.Pos(), n.Body.End()})
			}
		}
		return true
	})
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

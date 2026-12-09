package rules

import (
	"go/ast"
	"go/token"
	"regexp"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

var fsmMustFreeze = Rule{
	ID:        "fsm/must-freeze",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: project.ComponentsModule + "/fsm", Symbol: "MustFreeze"},
	Checks:    "state machines are frozen with `fsm.MustFreeze` in package-level variables",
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
		packageLevel := packageVarRanges(f)
		ast.Inspect(f, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok && isSymbol(calleeOf(pass.TypesInfo, call), "fsm.MustFreeze") && !inRanges(packageLevel, call.Pos()) {
				reportAt(pass, call.Pos(), "fsm.MustFreeze runs inside a function", Guidance{
					Design: "The machine is checked on each call, so a broken definition panics at its first use in a request instead of when the package loads",
					Change: "Declare var <agg>Machine = fsm.MustFreeze(new<Agg>Machine()) at package level in domain",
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
	Checks:    "`fsm.StateLabel` literals read `<aggregate>.<state>` in lowercase snake_case, such as `order.paid`",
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
	for _, f := range productionFiles(pass) {
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING || !isNamedSymbol(pass.TypesInfo.TypeOf(lit), "fsm.StateLabel") {
				return true
			}
			if label := strings.Trim(lit.Value, "\"`"); !fsmLabel.MatchString(label) {
				found, g := labelFinding(lit.Value, label)
				reportAt(pass, lit.Pos(), found, g)
			}
			return true
		})
	}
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

func inRanges(ranges [][2]token.Pos, pos token.Pos) bool {
	for _, r := range ranges {
		if pos >= r[0] && pos < r[1] {
			return true
		}
	}
	return false
}

package rules

import (
	"go/token"
	"go/types"
	"reflect"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/buildssa"
	"golang.org/x/tools/go/ssa"

	"github.com/go-jimu/jimu/internal/project"
)

// wrapFacts records what the error-returning functions of a package return, and the oops wraps of errors that functions of other packages return.
type wrapFacts struct {
	Returns map[string]wrapReturn
	Wraps   []pendingWrap
}

// wrapReturn tells whether a function returns an error that is no oops error, and names the functions of other packages whose errors it passes up.
type wrapReturn struct {
	Bare    bool
	Through []string
}

// pendingWrap is an oops wrap that is a second wrap when every function in Origins returns oops errors.
type pendingWrap struct {
	Position token.Position
	Message  string
	Origins  []string
}

func oopsAnalyzer(m *project.Model) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name:       analyzerName("err/oops-at-origin"),
		Doc:        "Errors are wrapped once, at their origin.",
		Requires:   []*analysis.Analyzer{buildssa.Analyzer},
		ResultType: reflect.TypeFor[*wrapFacts](),
		Run: func(pass *analysis.Pass) (any, error) {
			facts := &wrapFacts{Returns: map[string]wrapReturn{}}
			role := m.Role(pass.Pkg.Path())
			if s := ssaOf(pass); s != nil && role.Area != project.AreaExternal && role.Area != project.AreaGen {
				checkOops(pass, m, s, facts)
			}
			return facts, nil
		},
	}
}

func checkOops(pass *analysis.Pass, m *project.Model, s *buildssa.SSA, facts *wrapFacts) {
	rep := newReporter(pass)
	for _, fn := range s.SrcFuncs {
		if obj, ok := fn.Object().(*types.Func); ok && endsInError(fn.Signature) {
			facts.Returns[obj.FullName()] = returnOf(m, s.Pkg, obj, 0)
		}
		eachCall(fn, func(call ssa.CallInstruction) {
			wrap := calleeFunc(call.Common())
			if !isSymbol(wrap, "oops.Wrap", "oops.Wrapf", "oops.OopsErrorBuilder.Wrap", "oops.OopsErrorBuilder.Wrapf") {
				return
			}
			origin := errorOrigin(firstError(call.Common().Args))
			if origin == nil {
				return
			}
			returned := returnOf(m, s.Pkg, origin, 0)
			if returned.Bare {
				return
			}
			found, guidance := callName(wrap)+" wraps the error "+callName(origin)+" already returns", Guidance{
				Design: "An error becomes an oops error once, where it starts, and passes up unchanged from there",
				Change: "Return the error as it is, and add any context with oops.With where " + callName(origin) + " creates it",
			}
			if len(returned.Through) == 0 {
				rep.report(call.Pos(), found, guidance)
				return
			}
			if pos := pass.Fset.Position(call.Pos()); pos.IsValid() && !strings.HasSuffix(pos.Filename, "_test.go") {
				facts.Wraps = append(facts.Wraps, pendingWrap{Position: pos, Message: Message(found, guidance), Origins: returned.Through})
			}
		})
		checkTakenOver(m, rep, fn)
	}
}

func endsInError(sig *types.Signature) bool {
	return sig.Results().Len() > 0 && isErrorType(sig.Results().At(sig.Results().Len()-1).Type())
}

// returnOf summarises the errors f returns as pkg sees them: a function outside the module returns oops errors only when oops declares it, an interface method of the module is taken to return them, and a function of another package of the module is named in Through.
func returnOf(m *project.Model, pkg *ssa.Package, f *types.Func, depth int) wrapReturn {
	if f.Pkg() == nil || !inModule(m, f.Pkg().Path()) || m.Role(f.Pkg().Path()).Area == project.AreaGen {
		return wrapReturn{Bare: f.Pkg() == nil || f.Pkg().Path() != "github.com/samber/oops"}
	}
	if f.Pkg() != pkg.Pkg {
		if recv := f.Signature().Recv(); recv != nil && types.IsInterface(recv.Type()) {
			return wrapReturn{}
		}
		return wrapReturn{Through: []string{f.Origin().FullName()}}
	}
	fn := pkg.Prog.FuncValue(f)
	if fn == nil || fn.Blocks == nil || depth > 3 {
		return wrapReturn{}
	}
	var out wrapReturn
	for _, b := range fn.Blocks {
		if ret, ok := b.Instrs[len(b.Instrs)-1].(*ssa.Return); ok && len(ret.Results) > 0 {
			out = mergeReturns(out, valueReturn(m, pkg, ret.Results[len(ret.Results)-1], depth))
		}
	}
	return out
}

func valueReturn(m *project.Model, pkg *ssa.Package, v ssa.Value, depth int) wrapReturn {
	switch v := v.(type) {
	case *ssa.Const:
		return wrapReturn{Bare: !v.IsNil()}
	case *ssa.Phi:
		var out wrapReturn
		for _, e := range v.Edges {
			out = mergeReturns(out, valueReturn(m, pkg, e, depth))
		}
		return out
	case *ssa.Extract, *ssa.Call:
		if origin := errorOrigin(v); origin != nil {
			return returnOf(m, pkg, origin, depth+1)
		}
	}
	return wrapReturn{Bare: true}
}

func mergeReturns(a, b wrapReturn) wrapReturn {
	through := slices.Compact(slices.Sorted(slices.Values(append(append([]string(nil), a.Through...), b.Through...))))
	return wrapReturn{Bare: a.Bare || b.Bare, Through: through}
}

// checkCrossPackageWraps reports the wraps whose origins, functions of other packages, all return oops errors; an origin outside the packages of the run decides nothing.
func checkCrossPackageWraps(_ *project.Model, facts []any) []Finding {
	returns := map[string]wrapReturn{}
	wraps := map[token.Position]pendingWrap{}
	for _, f := range facts {
		wf, ok := f.(*wrapFacts)
		if !ok {
			continue
		}
		for name, r := range wf.Returns {
			returns[name] = r
		}
		for _, w := range wf.Wraps {
			wraps[w.Position] = w
		}
	}
	var wrapped func(name string, seen map[string]bool) bool
	wrapped = func(name string, seen map[string]bool) bool {
		r, ok := returns[name]
		if !ok || r.Bare {
			return false
		}
		if seen[name] {
			return true
		}
		seen[name] = true
		for _, next := range r.Through {
			if !wrapped(next, seen) {
				return false
			}
		}
		return true
	}
	var out []Finding
	for _, w := range wraps {
		if !slices.ContainsFunc(w.Origins, func(name string) bool { return !wrapped(name, map[string]bool{}) }) {
			out = append(out, Finding{Position: w.Position, Message: w.Message})
		}
	}
	slices.SortFunc(out, func(a, b Finding) int {
		return strings.Compare(a.Position.String(), b.Position.String())
	})
	return out
}

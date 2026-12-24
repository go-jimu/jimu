package rules

import (
	"go/token"
	"go/types"
	"slices"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ssa"

	"github.com/go-jimu/jimu/internal/project"
)

var noStaleAggregateReuse = Rule{
	ID:        "ddd/no-stale-aggregate-reuse",
	Kind:      KindDesign,
	Checks:    "a function saves an aggregate after its last change: once `agg` goes through a Repository write, as `tx/single-aggregate-per-within` reads one, such as `repo.Save(ctx, agg)`, or through the call that runs a callback with that write, such as `transactor.Within`, it is only read, assembled or drained, until the function loads or takes another aggregate into it, as each turn of a loop over aggregates and a retry that reads the aggregate again do; a change is a field assignment or a call of a pointer-receiver method returning nothing or only an `error`, the invariant check `Validate()` excepted",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostSSA,
	Scope:     ScopePackage,
	Analyzer:  ssaRule("ddd/no-stale-aggregate-reuse", "Aggregates are saved after their last change.", checkStaleAggregates),
}

func checkStaleAggregates(pass *analysis.Pass, m *project.Model, _ project.Role) {
	s := ssaOf(pass)
	if s == nil {
		return
	}
	summaries := summariesOf(pass, m)
	rep := newReporter(pass)
	g := Guidance{
		Design:    "The aggregate changes after its state was committed, so the change belongs to a later unit of work",
		Principle: "a use case runs one command on one aggregate and saves it as its last step",
		Change:    "Make every change before the aggregate is written, or give the later change its own use case that loads the aggregate again",
	}
	sites := writeSites(m, s.SrcFuncs)
	runs := map[ssa.Instruction][]writeSite{}
	for _, st := range sites {
		if st.at != st.write {
			runs[st.at] = append(runs[st.at], st)
		}
	}
	for _, st := range sites {
		name := typeName(st.write.Common().Args[st.arg].Type())
		after := " after " + methodName(st.write)
		forwardReach(st.at, reachOption{kill: redefines(st.agg)}, func(instr ssa.Instruction) {
			switch instr := instr.(type) {
			case ssa.CallInstruction:
				callee := calleeFunc(instr.Common())
				switch {
				case isRepositoryWrite(m, instr.Common()) && aggregateArg(m, instr.Common()) == st.agg:
					rep.report(instr.Pos(), name+" is written a second time"+after, g)
				case mutatesReceiver(m, callee) && receiverOf(instr.Common()) == st.agg:
					rep.report(instr.Pos(), name+"."+callee.Name()+" changes the aggregate"+after, g)
				case mutatesArgViaSummary(summaries, instr.Common(), callee, st.agg):
					rep.report(instr.Pos(), callName(callee)+" changes "+name+after, g)
				}
				for _, later := range runs[instr] {
					if later.agg == st.agg {
						rep.report(later.write.Pos(), name+" is written a second time"+after, g)
					}
				}
			case *ssa.Store:
				if fa, ok := instr.Addr.(*ssa.FieldAddr); ok && canonical(fa.X) == st.agg {
					rep.report(storePos(instr, fa), name+" changes a field"+after, g)
				}
			}
		})
	}
}

// writeSite is a point after which an aggregate counts as written: the Repository write itself, or a call in an enclosing function that runs the closure making that write.
type writeSite struct {
	write ssa.CallInstruction
	arg   int
	at    ssa.Instruction
	agg   ssa.Value
}

func writeSites(m *project.Model, funcs []*ssa.Function) []writeSite {
	var out []writeSite
	for _, fn := range funcs {
		eachCall(fn, func(write ssa.CallInstruction) {
			if !isRepositoryWrite(m, write.Common()) {
				return
			}
			for i, arg := range write.Common().Args {
				if isAggregate(m, arg.Type()) {
					out = liftWrite(out, writeSite{write: write, arg: i, at: write, agg: canonical(arg)})
					return
				}
			}
		})
	}
	return out
}

// liftWrite appends st and, when st's aggregate is a variable its closure captures, the site of each call in the enclosing function that runs the closure.
func liftWrite(out []writeSite, st writeSite) []writeSite {
	out = append(out, st)
	fv, ok := st.agg.(*ssa.FreeVar)
	if !ok {
		return out
	}
	fn := st.at.Parent()
	i := slices.Index(fn.FreeVars, fv)
	if i < 0 || fn.Parent() == nil {
		return out
	}
	for _, b := range fn.Parent().Blocks {
		for _, instr := range b.Instrs {
			mc, ok := instr.(*ssa.MakeClosure)
			if !ok || mc.Fn != fn {
				continue
			}
			for _, ref := range *mc.Referrers() {
				if call, ok := ref.(ssa.CallInstruction); ok {
					out = liftWrite(out, writeSite{write: st.write, arg: st.arg, at: call, agg: canonical(mc.Bindings[i])})
				}
			}
		}
	}
	return out
}

func storePos(st *ssa.Store, fa *ssa.FieldAddr) token.Pos {
	if st.Pos().IsValid() {
		return st.Pos()
	}
	return fa.Pos()
}

func aggregateArg(m *project.Model, common *ssa.CallCommon) ssa.Value {
	for _, arg := range common.Args {
		if isAggregate(m, arg.Type()) {
			return canonical(arg)
		}
	}
	return nil
}

func receiverOf(common *ssa.CallCommon) ssa.Value {
	if common.IsInvoke() || len(common.Args) == 0 {
		return nil
	}
	return canonical(common.Args[0])
}

func mutatesReceiver(m *project.Model, f *types.Func) bool {
	if f == nil || f.Name() == "Validate" || !isAggregate(m, recvType(f)) {
		return false
	}
	if _, ok := types.Unalias(recvType(f)).(*types.Pointer); !ok {
		return false
	}
	res := f.Signature().Results()
	return res.Len() == 0 || (res.Len() == 1 && types.Identical(res.At(0).Type(), types.Universe.Lookup("error").Type()))
}

func mutatesArgViaSummary(summaries *funcSummaries, common *ssa.CallCommon, callee *types.Func, agg ssa.Value) bool {
	if callee == nil || summaries == nil {
		return false
	}
	sub, ok := summaries.of(callee)
	if !ok || sub.MutatesParams == 0 {
		return false
	}
	offset := callArgOffset(common, callee)
	for i := offset; i < len(common.Args) && i-offset < 64; i++ {
		if sub.MutatesParams&(1<<(i-offset)) != 0 && canonical(common.Args[i]) == agg {
			return true
		}
	}
	return false
}

func canonical(v ssa.Value) ssa.Value {
	for {
		switch x := v.(type) {
		case *ssa.UnOp:
			if x.Op != token.MUL {
				return v
			}
			v = x.X
		case *ssa.ChangeType:
			v = x.X
		case *ssa.MakeInterface:
			v = x.X
		default:
			return v
		}
	}
}

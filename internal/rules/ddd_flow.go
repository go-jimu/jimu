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
	Checks:    "a function saves an aggregate after its last change: once `repo.Save(ctx, agg)` runs, or the call that runs a callback saving it such as `transactor.Within`, `agg` is only read, assembled or drained, until the function loads or takes another aggregate into it, as each turn of a loop over aggregates and a retry that reads the aggregate again do; a change is a field assignment or a call of a pointer-receiver method returning nothing or only an `error`, the invariant check `Validate()` excepted",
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
	rep := newReporter(pass)
	g := Guidance{
		Design:    "The aggregate changes after its state was committed, so the change belongs to a later unit of work",
		Principle: "a use case runs one command on one aggregate and saves it as its last step",
		Change:    "Make every change before Save, or give the later change its own use case that loads the aggregate again",
	}
	sites := saveSites(m, s.SrcFuncs)
	runs := map[ssa.Instruction][]saveSite{}
	for _, st := range sites {
		if st.at != st.save {
			runs[st.at] = append(runs[st.at], st)
		}
	}
	for _, st := range sites {
		name := typeName(st.save.Common().Args[st.arg].Type())
		eachAfter(st.at, st.agg, func(instr ssa.Instruction) {
			switch instr := instr.(type) {
			case ssa.CallInstruction:
				callee := calleeFunc(instr.Common())
				switch {
				case isRepositorySave(instr.Common()) && aggregateArg(m, instr.Common()) == st.agg:
					rep.report(instr.Pos(), name+" is saved a second time after Save", g)
				case mutatesReceiver(m, callee) && receiverOf(instr.Common()) == st.agg:
					rep.report(instr.Pos(), name+"."+callee.Name()+" changes the aggregate after Save", g)
				}
				for _, later := range runs[instr] {
					if later.agg == st.agg {
						rep.report(later.save.Pos(), name+" is saved a second time after Save", g)
					}
				}
			case *ssa.Store:
				if fa, ok := instr.Addr.(*ssa.FieldAddr); ok && canonical(fa.X) == st.agg {
					rep.report(storePos(instr, fa), name+" changes a field after Save", g)
				}
			}
		})
	}
}

// saveSite is a point after which an aggregate counts as saved: the Save call itself, or a call in an enclosing function that runs the closure making that Save.
type saveSite struct {
	save ssa.CallInstruction
	arg  int
	at   ssa.Instruction
	agg  ssa.Value
}

func saveSites(m *project.Model, funcs []*ssa.Function) []saveSite {
	var out []saveSite
	for _, fn := range funcs {
		eachCall(fn, func(save ssa.CallInstruction) {
			if !isRepositorySave(save.Common()) {
				return
			}
			for i, arg := range save.Common().Args {
				if isAggregate(m, arg.Type()) {
					out = liftSave(out, saveSite{save: save, arg: i, at: save, agg: canonical(arg)})
					return
				}
			}
		})
	}
	return out
}

// liftSave appends st and, when st's aggregate is a variable its closure captures, the site of each call in the enclosing function that runs the closure.
func liftSave(out []saveSite, st saveSite) []saveSite {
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
					out = liftSave(out, saveSite{save: st.save, arg: st.arg, at: call, agg: canonical(mc.Bindings[i])})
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

// eachAfter visits the instructions that may run after start while value still names what it named there: a path ends where value is defined again, as a loop does for a value its body defines.
func eachAfter(start ssa.Instruction, value ssa.Value, visit func(ssa.Instruction)) {
	defines := func(instr ssa.Instruction) bool {
		v, ok := instr.(ssa.Value)
		return ok && v == value
	}
	after := false
	for _, instr := range start.Block().Instrs {
		if after {
			if defines(instr) {
				return
			}
			visit(instr)
		}
		if instr == start {
			after = true
		}
	}
	seen := map[*ssa.BasicBlock]bool{}
	queue := append([]*ssa.BasicBlock(nil), start.Block().Succs...)
	for len(queue) > 0 {
		blk := queue[0]
		queue = queue[1:]
		if seen[blk] {
			continue
		}
		seen[blk] = true
		redefined := false
		for _, instr := range blk.Instrs {
			if redefined = defines(instr); redefined {
				break
			}
			if instr != start {
				visit(instr)
			}
		}
		if !redefined {
			queue = append(queue, blk.Succs...)
		}
	}
}

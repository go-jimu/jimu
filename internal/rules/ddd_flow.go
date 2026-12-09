package rules

import (
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ssa"

	"github.com/go-jimu/jimu/internal/project"
)

var noStaleAggregateReuse = Rule{
	ID:        "ddd/no-stale-aggregate-reuse",
	Kind:      KindDesign,
	Checks:    "a function saves an aggregate after its last change: once `repo.Save(ctx, agg)` runs, `agg` is only read, assembled or drained",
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
	for _, fn := range s.SrcFuncs {
		eachCall(fn, func(save ssa.CallInstruction) {
			if !isRepositorySave(save.Common()) {
				return
			}
			agg := aggregateArg(m, save.Common())
			if agg == nil {
				return
			}
			name := typeName(agg.Type())
			eachAfter(save, func(instr ssa.Instruction) {
				switch instr := instr.(type) {
				case ssa.CallInstruction:
					callee := calleeFunc(instr.Common())
					switch {
					case isRepositorySave(instr.Common()) && aggregateArg(m, instr.Common()) == agg:
						rep.report(instr.Pos(), name+" is saved a second time after Save", g)
					case mutatesReceiver(m, callee) && receiverOf(instr.Common()) == agg:
						rep.report(instr.Pos(), name+"."+callee.Name()+" changes the aggregate after Save", g)
					}
				case *ssa.Store:
					if fa, ok := instr.Addr.(*ssa.FieldAddr); ok && canonical(fa.X) == agg {
						rep.report(storePos(instr, fa), name+" changes a field after Save", g)
					}
				}
			})
		})
	}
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
	if f == nil || !isAggregate(m, recvType(f)) {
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

func eachAfter(start ssa.Instruction, visit func(ssa.Instruction)) {
	after := false
	for _, instr := range start.Block().Instrs {
		if after {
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
		for _, instr := range blk.Instrs {
			if instr != start {
				visit(instr)
			}
		}
		queue = append(queue, blk.Succs...)
	}
}

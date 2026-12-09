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
			if !isRepositorySave(calleeFunc(save.Common())) {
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
					case isRepositorySave(callee) && aggregateArg(m, instr.Common()) == agg:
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

var handlerSingleDelegation = Rule{
	ID:        "ddd/handler-single-delegation",
	Kind:      KindDesign,
	Checks:    "every execution path through a transport method or event handler, same-package helpers included, calls at most one Application or Query method, and a call in a loop counts as many; calls on a value that use case returned, such as a subscription's `Next` and `Close`, belong to that one call",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostSSA,
	Scope:     ScopePackage,
	Analyzer:  ssaRule("ddd/handler-single-delegation", "Handlers delegate once.", checkSingleDelegation),
}

func checkSingleDelegation(pass *analysis.Pass, m *project.Model, role project.Role) {
	s := ssaOf(pass)
	if s == nil || role.Area != project.AreaBusiness || role.Context == "" {
		return
	}
	rep := newReporter(pass)
	g := Guidance{
		Design:    "The handler orchestrates use cases, so the application method that owns the flow is missing",
		Principle: "transport translates a request into one use case or query and translates the result back",
		Change:    "Name the whole flow as one Application method, orchestrate there, and call that method from the handler",
	}
	for _, fn := range s.SrcFuncs {
		if fn.Parent() != nil || fn.Signature.Recv() == nil {
			continue
		}
		if role.Layer != project.LayerTransport && !isHandlerType(fn.Signature.Recv().Type(), pass.Pkg) {
			continue
		}
		useCases := useCaseCalls(m, role, s.Pkg, fn)
		paths := newPathCounter(func(call ssa.CallInstruction) bool { return useCases[call] }, delegationInline(s.Pkg))
		for _, extra := range paths.Repeats(fn) {
			found := fn.Name() + " calls a second use case on one path, " + callName(calleeFunc(extra.Common()))
			if inLoop(extra.Block()) {
				found = fn.Name() + " calls the use case " + callName(calleeFunc(extra.Common())) + " in a loop"
			}
			rep.report(extra.Pos(), found, g)
		}
	}
}

func useCaseCalls(m *project.Model, role project.Role, pkg *ssa.Package, fn *ssa.Function) map[ssa.CallInstruction]bool {
	calls := map[ssa.CallInstruction]bool{}
	returned := map[ssa.Value]bool{}
	seen := map[*ssa.Function]bool{}
	var visit func(*ssa.Function)
	visit = func(f *ssa.Function) {
		if seen[f] {
			return
		}
		seen[f] = true
		eachCall(f, func(call ssa.CallInstruction) {
			if onReturned(call.Common(), returned) {
				markReturned(call, returned)
				return
			}
			if isUseCase(m, role, calleeFunc(call.Common())) {
				calls[call] = true
				markReturned(call, returned)
				return
			}
			if callee := packageHelper(pkg, call); callee != nil {
				visit(callee)
			}
		})
		for _, anon := range f.AnonFuncs {
			visit(anon)
		}
	}
	visit(fn)
	return calls
}

func packageHelper(pkg *ssa.Package, call ssa.CallInstruction) *ssa.Function {
	callee := call.Common().StaticCallee()
	if callee == nil || callee.Pkg != pkg || callee.Blocks == nil || callee.Signature.Recv() != nil {
		return nil
	}
	return callee
}

func delegationInline(pkg *ssa.Package) func(ssa.Instruction) *ssa.Function {
	return func(instr ssa.Instruction) *ssa.Function {
		switch instr := instr.(type) {
		case ssa.CallInstruction:
			return packageHelper(pkg, instr)
		case *ssa.MakeClosure:
			if fn, ok := instr.Fn.(*ssa.Function); ok && !calledDirectly(instr) {
				return fn
			}
		}
		return nil
	}
}

func calledDirectly(closure *ssa.MakeClosure) bool {
	for _, ref := range *closure.Referrers() {
		if call, ok := ref.(ssa.CallInstruction); ok && call.Common().Value == closure {
			return true
		}
	}
	return false
}

func isUseCase(m *project.Model, from project.Role, f *types.Func) bool {
	if f == nil || f.Pkg() == nil {
		return false
	}
	r := m.Role(f.Pkg().Path())
	if r.Context != from.Context || r.Layer != project.LayerApplication {
		return false
	}
	recv := recvType(f)
	if recv == nil {
		return false
	}
	if _, ptr := recv.(*types.Pointer); ptr {
		return true
	}
	_, iface := recv.Underlying().(*types.Interface)
	return iface
}

func markReturned(call ssa.CallInstruction, returned map[ssa.Value]bool) {
	v := call.Value()
	if v == nil {
		return
	}
	returned[v] = true
	for _, ref := range *v.Referrers() {
		if ex, ok := ref.(*ssa.Extract); ok {
			returned[ex] = true
		}
	}
}

func onReturned(c *ssa.CallCommon, returned map[ssa.Value]bool) bool {
	recv := c.Value
	if !c.IsInvoke() {
		if len(c.Args) == 0 || c.Signature().Recv() == nil && (c.StaticCallee() == nil || c.StaticCallee().Signature.Recv() == nil) {
			return false
		}
		recv = c.Args[0]
	}
	for {
		switch v := recv.(type) {
		case *ssa.UnOp:
			recv = v.X
		case *ssa.ChangeType:
			recv = v.X
		case *ssa.MakeInterface:
			recv = v.X
		default:
			return returned[recv]
		}
	}
}

func sortedByPos(calls []ssa.CallInstruction) []ssa.CallInstruction {
	out := append([]ssa.CallInstruction(nil), calls...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Pos() < out[j-1].Pos(); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

package rules

import (
	"go/token"
	"go/types"
	"maps"

	"golang.org/x/tools/go/analysis/passes/buildssa"
	"golang.org/x/tools/go/ssa"
)

type reachOption struct {
	stopOnBackEdge bool
	kill           func(ssa.Instruction) bool
}

// forwardReach visits every instruction reachable from start in its function's CFG, stopping paths at kill instructions and optionally pruning natural loop back-edges.
func forwardReach(start ssa.Instruction, opt reachOption, visit func(ssa.Instruction)) {
	after := false
	for _, instr := range start.Block().Instrs {
		if after {
			if opt.kill != nil && opt.kill(instr) {
				return
			}
			visit(instr)
		}
		if instr == start {
			after = true
		}
	}
	seen := map[*ssa.BasicBlock]bool{}
	var queue []*ssa.BasicBlock
	push := func(from *ssa.BasicBlock) {
		for _, succ := range from.Succs {
			if opt.stopOnBackEdge && succ.Dominates(from) {
				continue
			}
			if !seen[succ] {
				queue = append(queue, succ)
			}
		}
	}
	push(start.Block())
	for len(queue) > 0 {
		blk := queue[0]
		queue = queue[1:]
		if seen[blk] {
			continue
		}
		seen[blk] = true
		killed := false
		for _, instr := range blk.Instrs {
			if opt.kill != nil && opt.kill(instr) {
				killed = true
				break
			}
			if instr != start {
				visit(instr)
			}
		}
		if !killed {
			push(blk)
		}
	}
}

// redefines returns a kill predicate that stops a path where target is defined again or overwritten through its Alloc cell.
func redefines(target ssa.Value) func(ssa.Instruction) bool {
	return func(instr ssa.Instruction) bool {
		if v, ok := instr.(ssa.Value); ok && v == target {
			return true
		}
		if st, ok := instr.(*ssa.Store); ok && st.Addr == target {
			return true
		}
		return false
	}
}

// ssaFuncOf returns the SSA function matching fn in s, or nil when absent.
func ssaFuncOf(s *buildssa.SSA, fn *types.Func) *ssa.Function {
	if s == nil || fn == nil {
		return nil
	}
	for _, f := range s.SrcFuncs {
		if f.Object() == fn {
			return f
		}
	}
	return nil
}

// propagatedValues returns every SSA value derived from root across calls, extracts, interface conversions, slices, alloc stores and non-loop phis.
func propagatedValues(root ssa.Value) map[ssa.Value]bool {
	out := map[ssa.Value]bool{root: true}
	queue := []ssa.Value{root}
	enqueue := func(v ssa.Value) {
		if v != nil && !out[v] {
			out[v] = true
			queue = append(queue, v)
		}
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		refs := cur.Referrers()
		if refs == nil {
			continue
		}
		for _, ref := range *refs {
			switch ref := ref.(type) {
			case *ssa.Call:
				if ref.Call.Value != cur {
					enqueue(ref)
				}
			case *ssa.Extract:
				enqueue(ref)
			case *ssa.MakeInterface:
				enqueue(ref)
			case *ssa.ChangeInterface:
				enqueue(ref)
			case *ssa.ChangeType:
				enqueue(ref)
			case *ssa.Slice:
				enqueue(ref)
			case *ssa.Phi:
				if !phiFromLoop(ref) {
					enqueue(ref)
				}
			case *ssa.Store:
				if ref.Val == cur {
					switch addr := ref.Addr.(type) {
					case *ssa.Alloc:
						enqueue(addr)
					case *ssa.IndexAddr:
						if alloc, ok := addr.X.(*ssa.Alloc); ok {
							enqueue(alloc)
						}
					}
				}
			case *ssa.UnOp:
				if ref.Op == token.MUL && ref.X == cur {
					enqueue(ref)
				}
			}
		}
	}
	return out
}

func phiFromLoop(phi *ssa.Phi) bool {
	if inLoop(phi.Block()) {
		return true
	}
	for _, pred := range phi.Block().Preds {
		if inLoop(pred) {
			return true
		}
	}
	return false
}

// paramStorageTaint computes flow-sensitively which SSA values in fn share backing storage with fn's parameters.
func paramStorageTaint(fn *ssa.Function) map[ssa.Value]bool {
	tainted := map[ssa.Value]bool{}
	for _, p := range fn.Params {
		tainted[p] = true
	}
	if len(fn.Blocks) == 0 {
		return tainted
	}
	in := make([]map[*ssa.Alloc]bool, len(fn.Blocks))
	for i := range in {
		in[i] = map[*ssa.Alloc]bool{}
	}
	for prev := -1; prev != len(tainted); {
		prev = len(tainted)
		queued := make([]bool, len(fn.Blocks))
		queued[0] = true
		work := []*ssa.BasicBlock{fn.Blocks[0]}
		for len(work) > 0 {
			blk := work[0]
			work = work[1:]
			state := maps.Clone(in[blk.Index])
			for _, instr := range blk.Instrs {
				stepParamTaint(instr, tainted, state)
			}
			for _, succ := range blk.Succs {
				changed := !queued[succ.Index]
				for cell, on := range state {
					if on && !in[succ.Index][cell] {
						in[succ.Index][cell] = true
						changed = true
					}
				}
				if changed {
					queued[succ.Index] = true
					work = append(work, succ)
				}
			}
		}
	}
	return tainted
}

func stepParamTaint(instr ssa.Instruction, tainted map[ssa.Value]bool, cells map[*ssa.Alloc]bool) {
	switch instr := instr.(type) {
	case *ssa.Store:
		if cell, ok := instr.Addr.(*ssa.Alloc); ok {
			cells[cell] = tainted[instr.Val]
		}
	case *ssa.UnOp:
		if instr.Op != token.MUL {
			return
		}
		if cell, ok := instr.X.(*ssa.Alloc); ok {
			tainted[instr] = cells[cell]
			return
		}
		if tainted[instr.X] {
			tainted[instr] = true
		}
	case *ssa.FieldAddr:
		if tainted[instr.X] {
			tainted[instr] = true
		}
	case *ssa.IndexAddr:
		if tainted[instr.X] {
			tainted[instr] = true
		}
	case *ssa.Index:
		if tainted[instr.X] {
			tainted[instr] = true
		}
	case *ssa.Slice:
		if tainted[instr.X] {
			tainted[instr] = true
		}
	case *ssa.Lookup:
		if tainted[instr.X] {
			tainted[instr] = true
		}
	case *ssa.Extract:
		if tainted[instr.Tuple] {
			tainted[instr] = true
		}
	case *ssa.ChangeType:
		if tainted[instr.X] {
			tainted[instr] = true
		}
	case *ssa.MakeInterface:
		if tainted[instr.X] {
			tainted[instr] = true
		}
	case *ssa.ChangeInterface:
		if tainted[instr.X] {
			tainted[instr] = true
		}
	case *ssa.Phi:
		for _, e := range instr.Edges {
			if tainted[e] {
				tainted[instr] = true
				break
			}
		}
	case *ssa.Call:
		if b, ok := instr.Call.Value.(*ssa.Builtin); ok && b.Name() == "append" && len(instr.Call.Args) > 0 && tainted[instr.Call.Args[0]] {
			tainted[instr] = true
		}
	}
}

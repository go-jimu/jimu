package rules

import (
	"go/types"

	"golang.org/x/tools/go/ssa"
)

// eachRuns finds the function values a function runs once for each of several items: one it calls or hands to other code in a loop, alone or captured by a func literal that is, and one it passes to a function of the package or of another that does.
type eachRuns struct {
	pkg       *ssa.Package
	summaries *funcSummaries
	memo      map[eachKey]bool
	busy      map[eachKey]bool
}

// eachKey is a value asked whether it runs: each asks for once for each of several items, and otherwise once is enough.
type eachKey struct {
	v    ssa.Value
	each bool
}

func newEachRuns(pkg *ssa.Package, summaries *funcSummaries) *eachRuns {
	return &eachRuns{pkg: pkg, summaries: summaries, memo: map[eachKey]bool{}, busy: map[eachKey]bool{}}
}

// Hands reports whether call passes fn to a function that runs it once for each of several items.
func (r *eachRuns) Hands(call ssa.CallInstruction, fn *ssa.Function) bool {
	for i, arg := range call.Common().Args {
		for _, rf := range resolveFuncValues(arg) {
			if rf.Fn == fn && (rf.Fn.Synthetic == "range-over-func yield" || r.taken(call, i)) {
				return true
			}
		}
	}
	return false
}

// Params returns one bit for each parameter of fn after the receiver that fn runs once for each of several items.
func (r *eachRuns) Params(fn *ssa.Function) uint64 {
	var out uint64
	for p, i := range inputIndex(fn) {
		if _, param := p.(*ssa.Parameter); !param {
			continue
		}
		if _, isFunc := p.Type().Underlying().(*types.Signature); isFunc && r.runs(p, true) {
			out |= 1 << i
		}
	}
	return out
}

func (r *eachRuns) runs(v ssa.Value, each bool) bool {
	key := eachKey{v, each}
	if out, ok := r.memo[key]; ok {
		return out
	}
	if r.busy[key] || v.Referrers() == nil {
		return false
	}
	r.busy[key] = true
	out := false
	for _, ref := range *v.Referrers() {
		if r.through(v, ref, each) {
			out = true
			break
		}
	}
	delete(r.busy, key)
	r.memo[key] = out
	return out
}

func (r *eachRuns) through(v ssa.Value, ref ssa.Instruction, each bool) bool {
	switch ref := ref.(type) {
	case ssa.CallInstruction:
		common := ref.Common()
		turns := !each || inLoop(ref.Block()) || ref.Parent().Synthetic == "range-over-func yield"
		if !common.IsInvoke() && common.Value == v && turns {
			return true
		}
		for i, arg := range common.Args {
			if arg == v && (turns || r.taken(ref, i)) {
				return true
			}
		}
	case *ssa.MakeClosure:
		fn, ok := ref.Fn.(*ssa.Function)
		if !ok {
			return false
		}
		for i, b := range ref.Bindings {
			if b != v || i >= len(fn.FreeVars) {
				continue
			}
			if r.runs(fn.FreeVars[i], each) || each && r.runs(fn.FreeVars[i], false) && (fn.Synthetic == "range-over-func yield" || r.runs(ref, true)) {
				return true
			}
		}
	case *ssa.Store:
		if cell, ok := ref.Addr.(*ssa.Alloc); ok && ref.Val == v {
			return r.runs(cell, each)
		}
	case *ssa.UnOp:
		return r.runs(ref, each)
	case *ssa.ChangeType:
		return r.runs(ref, each)
	case *ssa.MakeInterface:
		return r.runs(ref, each)
	case *ssa.Phi:
		return r.runs(ref, each)
	}
	return false
}

// taken reports whether the function call reaches runs its argument i once for each of several items.
func (r *eachRuns) taken(call ssa.CallInstruction, i int) bool {
	common := call.Common()
	if targets := resolveCallTargets(call, r.pkg); len(targets) > 0 {
		for _, t := range targets {
			idx := i
			if common.IsInvoke() && t.Fn.Signature.Recv() != nil {
				idx++
			}
			if idx < len(t.Fn.Params) && r.runs(t.Fn.Params[idx], true) {
				return true
			}
		}
		return false
	}
	callee := calleeFunc(common)
	sub, ok := r.summaries.of(callee)
	idx := i - callArgOffset(common, callee)
	return ok && idx >= 0 && idx < 64 && sub.RunsEachParams&(1<<idx) != 0
}

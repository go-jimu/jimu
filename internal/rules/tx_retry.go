package rules

import (
	"go/constant"
	"go/token"

	"golang.org/x/tools/go/ssa"
)

func isRetryOpen(open ssa.CallInstruction) bool {
	errVal := openErrValue(open)
	if errVal == nil || errVal.Referrers() == nil {
		return false
	}
	nilVal := map[ssa.Value]bool{}
	known := map[ssa.Value]bool{}
	var propagate func(ssa.Value, bool) bool
	propagate = func(v ssa.Value, whenNil bool) bool {
		if known[v] {
			return false
		}
		known[v] = true
		nilVal[v] = whenNil
		if v.Referrers() == nil {
			return false
		}
		for _, ref := range *v.Referrers() {
			switch ref := ref.(type) {
			case *ssa.If:
				if len(ref.Block().Succs) < 2 {
					continue
				}
				succ := ref.Block().Succs[1]
				if whenNil {
					succ = ref.Block().Succs[0]
				}
				if !reaches([]*ssa.BasicBlock{succ}, open.Block()) {
					return true
				}
			case *ssa.UnOp:
				if ref.Op == token.NOT && propagate(ref, !whenNil) {
					return true
				}
			case *ssa.Phi:
				if phiWhenNil, ok := evalPhiWhenNil(ref, known, nilVal); ok && propagate(ref, phiWhenNil) {
					return true
				}
			}
		}
		return false
	}
	for _, ref := range *errVal.Referrers() {
		switch ref := ref.(type) {
		case *ssa.BinOp:
			if !isNilConst(ref.X) && !isNilConst(ref.Y) {
				continue
			}
			if ref.Op == token.EQL && propagate(ref, true) {
				return true
			}
			if ref.Op == token.NEQ && propagate(ref, false) {
				return true
			}
		case *ssa.Call:
			callee := calleeFunc(&ref.Call)
			if callee != nil && callee.Pkg() != nil && callee.Pkg().Path() == "errors" && callee.Name() == "Is" {
				if propagate(ref, false) {
					return true
				}
			}
		}
	}
	return false
}

func evalPhiWhenNil(phi *ssa.Phi, known, nilVal map[ssa.Value]bool) (bool, bool) {
	if len(phi.Edges) != 2 {
		return false, false
	}
	vals := [2]bool{}
	for i, e := range phi.Edges {
		switch {
		case known[e]:
			vals[i] = nilVal[e]
		case isBoolConst(e, true):
			vals[i] = true
		case isBoolConst(e, false):
			vals[i] = false
		default:
			return false, false
		}
	}
	if vals[0] == vals[1] {
		return vals[0], true
	}
	for i, pred := range phi.Block().Preds {
		if len(pred.Instrs) == 0 {
			continue
		}
		br, ok := pred.Instrs[len(pred.Instrs)-1].(*ssa.If)
		if !ok || !known[br.Cond] || len(pred.Succs) < 2 {
			continue
		}
		taken := pred.Succs[1]
		if nilVal[br.Cond] {
			taken = pred.Succs[0]
		}
		if taken == phi.Block() {
			return vals[i], true
		}
		return vals[1-i], true
	}
	return false, false
}

func openErrValue(open ssa.CallInstruction) ssa.Value {
	v := open.Value()
	if v == nil {
		return nil
	}
	if isErrorType(v.Type()) {
		return v
	}
	if v.Referrers() == nil {
		return nil
	}
	for _, ref := range *v.Referrers() {
		if ex, ok := ref.(*ssa.Extract); ok && isErrorType(ex.Type()) {
			return ex
		}
	}
	return nil
}

func isNilConst(v ssa.Value) bool {
	c, ok := v.(*ssa.Const)
	return ok && c.IsNil()
}

func isBoolConst(v ssa.Value, want bool) bool {
	c, ok := v.(*ssa.Const)
	return ok && c.Value != nil && c.Value.Kind() == constant.Bool && constant.BoolVal(c.Value) == want
}

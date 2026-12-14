package rules

import (
	"go/constant"
	"go/token"

	"golang.org/x/tools/go/ssa"
)

func retryFailEdges(call ssa.CallInstruction) []cfgEdge {
	errVal := openErrValue(call)
	if errVal == nil || errVal.Referrers() == nil {
		return nil
	}
	nilVal := map[ssa.Value]bool{}
	known := map[ssa.Value]bool{}
	var edges []cfgEdge
	var propagate func(ssa.Value, bool)
	propagate = func(v ssa.Value, whenNil bool) {
		if known[v] {
			return
		}
		known[v] = true
		nilVal[v] = whenNil
		if v.Referrers() == nil {
			return
		}
		for _, ref := range *v.Referrers() {
			switch ref := ref.(type) {
			case *ssa.If:
				if len(ref.Block().Succs) < 2 {
					continue
				}
				nilSucc, errSucc := ref.Block().Succs[1], ref.Block().Succs[0]
				if whenNil {
					nilSucc, errSucc = ref.Block().Succs[0], ref.Block().Succs[1]
				}
				if !reaches([]*ssa.BasicBlock{nilSucc}, call.Block()) {
					edges = append(edges, cfgEdge{from: ref.Block(), to: errSucc})
				}
			case *ssa.UnOp:
				if ref.Op == token.NOT {
					propagate(ref, !whenNil)
				}
			case *ssa.Phi:
				if phiWhenNil, ok := evalPhiWhenNil(ref, known, nilVal); ok {
					propagate(ref, phiWhenNil)
				}
			}
		}
	}
	for _, ref := range *errVal.Referrers() {
		switch ref := ref.(type) {
		case *ssa.BinOp:
			if !isNilConst(ref.X) && !isNilConst(ref.Y) {
				continue
			}
			if ref.Op == token.EQL {
				propagate(ref, true)
			}
			if ref.Op == token.NEQ {
				propagate(ref, false)
			}
		case *ssa.Call:
			callee := calleeFunc(&ref.Call)
			if callee != nil && callee.Pkg() != nil && callee.Pkg().Path() == "errors" && (callee.Name() == "Is" || callee.Name() == "As") {
				propagate(ref, false)
			}
		}
	}
	return edges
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

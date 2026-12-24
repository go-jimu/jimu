package rules

import (
	"slices"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ssa"

	"github.com/go-jimu/jimu/internal/project"
)

var dispatchRecordedEvents = Rule{
	ID:        "outbox/dispatch-recorded-events",
	Kind:      KindDesign,
	Checks:    "a function that hands an aggregate value to a Repository write, as `tx/single-aggregate-per-within` reads one, after calling an event-recording function on it (a domain method or factory that directly or transitively calls `event.Events.Add` or `event.Collection.Add`) also drains that value's events (`Drain`, or a function that drains or dispatches for the aggregate or the events field it is handed), func literals included, and returning the drained events hands them to the caller; a function that dispatches events from another source, or hands events to a function without their aggregate, lies outside the check",
	Severity:  SeverityError,
	Mechanism: MechTx,
	Cost:      CostSSA,
	When:      []project.Capability{project.CapOutbox},
	Scope:     ScopePackage,
	Analyzer: regionRule("outbox/dispatch-recorded-events", "Recorded domain events are dispatched when their aggregate is written.", func(pass *analysis.Pass, m *project.Model, r *txRegions) {
		rep := newReporter(pass)
		for _, fn := range r.SSA.SrcFuncs {
			if fn.Parent() != nil {
				continue
			}
			t := &eventTrace{m: m, summaries: r.Summaries, recorded: map[ssa.Value]bool{}, drained: map[ssa.Value]bool{}}
			t.visit(fn)
			if t.handedOn {
				continue
			}
			for _, w := range t.writes {
				arg := aggregateOperand(m, w.Common())
				if agg := rootOf(arg); t.recorded[agg] && !t.drained[agg] {
					write := methodName(w)
					rep.report(w.Pos(), typeName(arg.Type())+" is handed to "+write+" after recording Domain Events without dispatching them", Guidance{
						Design:    "The aggregate records Domain Events before " + write + " and leaves them undrained, so must-run and best-effort reactions miss the change",
						Principle: "a Domain Event commits with the aggregate that raised it",
						Change:    "Call dispatcher.DispatchAll(ctx, agg.Events.Drain()) inside the same transaction callback right after " + write,
					})
				}
			}
		}
	}),
}

// eventTrace collects, over a function and its func literals, the aggregate values that record events, those whose events are drained, and the Repository writes that take one; handedOn is set by a dispatch of events no aggregate was drained for.
type eventTrace struct {
	m         *project.Model
	summaries *funcSummaries
	recorded  map[ssa.Value]bool
	drained   map[ssa.Value]bool
	writes    []ssa.CallInstruction
	handedOn  bool
}

func (t *eventTrace) visit(fn *ssa.Function) {
	eachCall(fn, func(call ssa.CallInstruction) {
		common := call.Common()
		callee := calleeFunc(common)
		sub, _ := t.summaries.of(callee)
		switch {
		case isRepositoryWrite(t.m, common):
			if aggregateOperand(t.m, common) != nil {
				t.writes = append(t.writes, call)
			}
		case isDrain(callee):
			switch {
			case common.IsInvoke():
				t.drained[rootOf(common.Value)] = true
			case len(common.Args) > 0:
				t.drained[rootOf(common.Args[0])] = true
			}
		case isDispatch(callee):
			t.handedOn = t.handedOn || !slices.ContainsFunc(common.Args, t.drainResult)
		case sub.DrainsEvents || sub.Dispatches:
			owned := false
			for _, arg := range common.Args {
				if root := rootOf(arg); isAggregate(t.m, arg.Type()) || isAggregate(t.m, root.Type()) {
					t.drained[root] = true
					owned = true
				}
			}
			t.handedOn = t.handedOn || !owned
		}
		if sub.RecordsEvents {
			t.record(call)
		}
	})
	for _, anon := range fn.AnonFuncs {
		t.visit(anon)
	}
}

// record marks the aggregate a recording call is made on and the aggregates it returns, with the variables they are assigned to.
func (t *eventTrace) record(call ssa.CallInstruction) {
	common := call.Common()
	if !common.IsInvoke() && len(common.Args) > 0 && isAggregate(t.m, recvType(calleeFunc(common))) {
		t.recorded[rootOf(common.Args[0])] = true
	}
	v := call.Value()
	if v == nil {
		return
	}
	results := []ssa.Value{v}
	if refs := v.Referrers(); refs != nil {
		for _, ref := range *refs {
			if ex, ok := ref.(*ssa.Extract); ok {
				results = append(results, ex)
			}
		}
	}
	for _, res := range results {
		if !isAggregate(t.m, res.Type()) {
			continue
		}
		t.recorded[res] = true
		if refs := res.Referrers(); refs != nil {
			for _, ref := range *refs {
				if st, ok := ref.(*ssa.Store); ok && st.Val == res {
					t.recorded[rootOf(st.Addr)] = true
				}
			}
		}
	}
}

// drainResult reports whether v is the result of a call that drains the events of an aggregate.
func (t *eventTrace) drainResult(v ssa.Value) bool {
	call, ok := canonical(v).(*ssa.Call)
	if !ok {
		return false
	}
	callee := calleeFunc(&call.Call)
	sub, _ := t.summaries.of(callee)
	return isDrain(callee) || sub.DrainsEvents
}

func aggregateOperand(m *project.Model, common *ssa.CallCommon) ssa.Value {
	for _, arg := range common.Args {
		if isAggregate(m, arg.Type()) {
			return arg
		}
	}
	return nil
}

// rootOf returns the variable or value v reads from: through loads, conversions and field selections, and through a func literal's captured variable to the variable it captures.
func rootOf(v ssa.Value) ssa.Value {
	for {
		v = canonical(v)
		switch x := v.(type) {
		case *ssa.FieldAddr:
			v = x.X
		case *ssa.Field:
			v = x.X
		case *ssa.FreeVar:
			b := capturedBy(x)
			if b == nil {
				return v
			}
			v = b
		default:
			return v
		}
	}
}

// capturedBy returns the value the enclosing function binds to the captured variable fv, or nil when no closure of it is made there.
func capturedBy(fv *ssa.FreeVar) ssa.Value {
	fn := fv.Parent()
	i := slices.Index(fn.FreeVars, fv)
	if i < 0 || fn.Parent() == nil {
		return nil
	}
	for _, b := range fn.Parent().Blocks {
		for _, instr := range b.Instrs {
			if mc, ok := instr.(*ssa.MakeClosure); ok && mc.Fn == fn && i < len(mc.Bindings) {
				return mc.Bindings[i]
			}
		}
	}
	return nil
}

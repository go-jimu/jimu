package rules

import (
	"go/types"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ssa"

	"github.com/go-jimu/jimu/internal/project"
)

var handlerSingleDelegation = Rule{
	ID:        "ddd/handler-single-delegation",
	Kind:      KindDesign,
	Checks:    "every execution path through a transport method or a handler method (one a registration interface declares or a typed `Bind` takes), the package's functions and the type's other methods it calls included, calls at most one use case, an exported Application or Query method taking `ctx` first, and a call in a loop counts as many; a func literal handed to other code is a handler of its own, and calls on a value that use case returned, such as a cursor's `Next(ctx)`, belong to that one call; the diagnostic is at the statement that calls again, the use case call or the call to the function that makes it, so each handler that reaches one helper is reported at its own call",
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
		if role.Layer != project.LayerTransport && !isHandlerMethod(m, fn.Signature.Recv().Type(), fn.Name(), fn.Signature, pass.Pkg) {
			continue
		}
		d := newDelegation(m, role, s.Pkg, fn)
		for _, root := range d.roots {
			paths := unitPaths(root, func(call ssa.CallInstruction) bool { return d.useCases[call] }, d.inline)
			name := declaredIn(root).Name()
			for _, extra := range paths.Repeats(root) {
				reached := siteName(extra.Common())
				found := name + " calls a second use case on one path, " + reached
				change := g
				if paths.Looped(extra) {
					change.Change = "Call one Application method that ranges over what a query lists when persisted state lists the items left, or that enqueues one task for each item or dispatches one Domain Event for each in the transaction of the change they follow from; the task handler or must-run Event Handler of one item calls the use case for it"
				}
				switch through, looped := !d.useCases[extra], paths.Looped(extra); {
				case through && looped:
					found = name + " calls a use case in a loop through " + reached
				case looped:
					found = name + " calls the use case " + reached + " in a loop"
				case through:
					found = name + " calls a second use case on one path through " + reached
				}
				rep.report(extra.Pos(), found, change)
			}
		}
	}
}

// delegation is what one handler method reaches: its use-case calls, the helpers it runs in place and the func literals it hands to other code.
//
// A helper is a function of the handler's package, or a method of the
// handler's own type, that the handler calls; a func literal called where
// it is made runs in place too. A func literal handed to other code, such as
// a route registered on a mux, is a root analysed on its own, as is each
// helper, so a repeat is a statement of the function that makes it. returned holds
// the values a use case returned, followed into helpers and func literals.
type delegation struct {
	m        *project.Model
	role     project.Role
	pkg      *ssa.Package
	handler  *types.Named
	useCases map[ssa.CallInstruction]bool
	returned map[ssa.Value]bool
	visited  map[*ssa.Function]bool
	inPlace  map[*ssa.Function]bool
	order    []*ssa.Function
	roots    []*ssa.Function
}

func newDelegation(m *project.Model, role project.Role, pkg *ssa.Package, fn *ssa.Function) *delegation {
	d := &delegation{m: m, role: role, pkg: pkg, handler: namedTypeOf(fn.Signature.Recv().Type()), returned: map[ssa.Value]bool{}}
	for known := -1; known != len(d.returned); {
		known = len(d.returned)
		d.useCases = map[ssa.CallInstruction]bool{}
		d.visited = map[*ssa.Function]bool{}
		d.inPlace = map[*ssa.Function]bool{}
		d.order = nil
		d.visit(fn)
	}
	d.roots = []*ssa.Function{fn}
	for _, f := range d.order {
		if f != fn && (f.Parent() == nil || !d.inPlace[f]) {
			d.roots = append(d.roots, f)
		}
	}
	return d
}

func (d *delegation) visit(f *ssa.Function) {
	if d.visited[f] {
		return
	}
	d.visited[f] = true
	d.order = append(d.order, f)
	for _, b := range f.Blocks {
		for _, instr := range b.Instrs {
			switch instr := instr.(type) {
			case *ssa.MakeClosure:
				d.passBindings(instr)
			case ssa.CallInstruction:
				d.visitCall(instr)
			}
		}
	}
	for _, anon := range f.AnonFuncs {
		d.visit(anon)
	}
}

func (d *delegation) visitCall(call ssa.CallInstruction) {
	common := call.Common()
	for _, rf := range resolveFuncValues(common.Value) {
		if rf.Fn.Parent() != nil {
			d.inPlace[rf.Fn] = true
		}
	}
	switch {
	case d.onReturned(common):
		d.markReturned(call)
	case d.isUseCase(common):
		d.useCases[call] = true
		d.markReturned(call)
	default:
		for _, h := range d.helpers(call) {
			offset := 0
			if common.IsInvoke() && h.Signature.Recv() != nil {
				offset = 1
			}
			for i, arg := range common.Args {
				if idx := i + offset; idx < len(h.Params) && d.traces(arg, map[ssa.Value]bool{}) {
					d.returned[h.Params[idx]] = true
				}
			}
			d.visit(h)
		}
	}
}

func (d *delegation) passBindings(mc *ssa.MakeClosure) {
	fn, ok := mc.Fn.(*ssa.Function)
	if !ok {
		return
	}
	for i, b := range mc.Bindings {
		if i < len(fn.FreeVars) && d.traces(b, map[ssa.Value]bool{}) {
			d.returned[fn.FreeVars[i]] = true
		}
	}
}

func (d *delegation) inline(instr ssa.Instruction) []*ssa.Function {
	if call, ok := instr.(ssa.CallInstruction); ok {
		return d.helpers(call)
	}
	return nil
}

func (d *delegation) helpers(call ssa.CallInstruction) []*ssa.Function {
	var out []*ssa.Function
	for _, t := range resolveCallTargets(call, d.pkg) {
		callee := t.Fn
		if recv := callee.Signature.Recv(); recv != nil && !call.Common().IsInvoke() && namedTypeOf(recv.Type()) != d.handler {
			continue
		}
		out = append(out, callee)
	}
	return out
}

func (d *delegation) isUseCase(common *ssa.CallCommon) bool {
	f := calleeFunc(common)
	if f == nil || !f.Exported() {
		return false
	}
	params := f.Signature().Params()
	if params.Len() == 0 || !isContext(params.At(0).Type()) {
		return false
	}
	n := namedTypeOf(siteRecv(common))
	if n == nil || n == d.handler || types.IsInterface(n) || n.Obj().Pkg() == nil {
		return false
	}
	r := d.m.Role(n.Obj().Pkg().Path())
	return r.Context == d.role.Context && r.Layer == project.LayerApplication
}

func (d *delegation) markReturned(call ssa.CallInstruction) {
	v := call.Value()
	if v == nil {
		return
	}
	d.returned[v] = true
	for _, ref := range *v.Referrers() {
		if ex, ok := ref.(*ssa.Extract); ok {
			d.returned[ex] = true
		}
	}
}

func (d *delegation) onReturned(c *ssa.CallCommon) bool {
	if c.IsInvoke() {
		return d.traces(c.Value, map[ssa.Value]bool{})
	}
	if f := calleeFunc(c); f == nil || f.Signature().Recv() == nil || len(c.Args) == 0 {
		return false
	}
	return d.traces(c.Args[0], map[ssa.Value]bool{})
}

func (d *delegation) traces(v ssa.Value, seen map[ssa.Value]bool) bool {
	if d.returned[v] {
		return true
	}
	if seen[v] {
		return false
	}
	seen[v] = true
	switch v := v.(type) {
	case *ssa.UnOp:
		return d.traces(v.X, seen)
	case *ssa.ChangeType:
		return d.traces(v.X, seen)
	case *ssa.MakeInterface:
		return d.traces(v.X, seen)
	case *ssa.Phi:
		for _, e := range v.Edges {
			if d.traces(e, seen) {
				return true
			}
		}
	case *ssa.Alloc:
		for _, ref := range *v.Referrers() {
			if st, ok := ref.(*ssa.Store); ok && st.Addr == v && d.traces(st.Val, seen) {
				return true
			}
		}
	}
	return false
}

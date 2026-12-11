package rules

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

var lifecycleMethods = map[string]bool{"Start": true, "Close": true, "Shutdown": true}

var portNoLifecycleMethods = Rule{
	ID:        "ddd/port-no-lifecycle-methods",
	Kind:      KindDesign,
	Checks:    "domain and application ports name business capabilities; `Start`, `Close` and `Shutdown` that take nothing but a context belong to the runtime in `internal/pkg/runtime`, while one that takes a business value is a business operation; a handle a port method returns, such as a subscription, may have `Close`",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer:  customRule("ddd/port-no-lifecycle-methods", "Ports carry business capabilities only.", checkPortLifecycle),
}

func checkPortLifecycle(pass *analysis.Pass, _ *project.Model, role project.Role) {
	if (role.Layer != project.LayerDomain && role.Layer != project.LayerApplication) || pass.TypesInfo == nil {
		return
	}
	specs := typeSpecs(productionFiles(pass))
	handles := returnedHandles(pass, specs)
	for _, ts := range specs {
		obj := pass.TypesInfo.Defs[ts.Name]
		if obj == nil {
			continue
		}
		iface, ok := obj.Type().Underlying().(*types.Interface)
		if !ok {
			continue
		}
		for i := range iface.NumMethods() {
			method := iface.Method(i)
			if !lifecycleMethods[method.Name()] || !lifecycleSignature(method.Signature()) || method.Name() == "Close" && handles[obj] {
				continue
			}
			pos := method.Pos()
			if pos < ts.Pos() || pos > ts.End() {
				pos = ts.Name.Pos()
			}
			reportAt(pass, pos, "port "+ts.Name.Name+" declares "+method.Name(), Guidance{
				Design:    "The port mixes a runtime concern into a business capability",
				Principle: "ports name what the business needs, and the runtime in internal/pkg/runtime owns starting and stopping",
				Change:    "Keep " + ts.Name.Name + " to its business methods and register the adapter's lifecycle in internal/pkg/runtime (runtime.Contribute or an fx hook)",
			})
		}
	}
}

// lifecycleSignature reports whether sig takes nothing but a context, as a method that starts or stops a runtime does.
func lifecycleSignature(sig *types.Signature) bool {
	for i := range sig.Params().Len() {
		if !isContext(sig.Params().At(i).Type()) {
			return false
		}
	}
	return true
}

func returnedHandles(pass *analysis.Pass, specs []*ast.TypeSpec) map[types.Object]bool {
	out := map[types.Object]bool{}
	for _, ts := range specs {
		obj := pass.TypesInfo.Defs[ts.Name]
		if obj == nil {
			continue
		}
		iface, ok := obj.Type().Underlying().(*types.Interface)
		if !ok {
			continue
		}
		for i := range iface.NumMethods() {
			results := iface.Method(i).Signature().Results()
			for j := range results.Len() {
				if n := namedTypeOf(results.At(j).Type()); n != nil && n.Obj() != obj {
					out[n.Obj()] = true
				}
			}
		}
	}
	return out
}

func typeSpecs(files []*ast.File) []*ast.TypeSpec {
	var out []*ast.TypeSpec
	for _, f := range files {
		for _, d := range f.Decls {
			if gd, ok := d.(*ast.GenDecl); ok && gd.Tok == token.TYPE {
				for _, spec := range gd.Specs {
					out = append(out, spec.(*ast.TypeSpec))
				}
			}
		}
	}
	return out
}

var noWrapperForAdoptedContracts = Rule{
	ID:        "ddd/no-wrapper-for-adopted-contracts",
	Kind:      KindDesign,
	Checks:    "code depends on `transaction.Transactor`, `event.Dispatcher`, `message.Publisher` and `task.Enqueuer` directly rather than on a local interface restating them, which is one that declares a method with the name and signature of theirs, alone or beside other methods; an interface whose one method has the signature of `Within` under another name restates the Transactor (heuristic: a port that runs a callback for another purpose, such as under a lock, is reported too)",
	Severity:  SeverityWarning,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer:  customRule("ddd/no-wrapper-for-adopted-contracts", "Adopted contracts are used as they are.", checkAdoptedWrappers),
}

var adoptedContracts = map[string]string{
	"Within(context.Context, func(context.Context) error) error":                                                                   "transaction.Transactor",
	"Publish(context.Context, github.com/go-jimu/components/message.Message) error":                                                "message.Publisher",
	"Enqueue(context.Context, github.com/go-jimu/components/task.Task, ...github.com/go-jimu/components/task.EnqueueOption) error": "task.Enqueuer",
}

const transactorSignature = "(context.Context, func(context.Context) error) error"

func checkAdoptedWrappers(pass *analysis.Pass, m *project.Model, _ project.Role) {
	if pass.TypesInfo == nil || !m.Recognises(project.ComponentsModule) {
		return
	}
	for _, ts := range typeSpecs(productionFiles(pass)) {
		obj := pass.TypesInfo.Defs[ts.Name]
		if obj == nil {
			continue
		}
		iface, ok := obj.Type().Underlying().(*types.Interface)
		if !ok {
			continue
		}
		adopted, own := restatedContracts(iface)
		found := ts.Name.Name + " restates " + strings.Join(adopted, " and ")
		if len(adopted) == 0 && iface.NumMethods() == 1 && signatureKey(iface.Method(0).Signature()) == transactorSignature {
			adopted = []string{"transaction.Transactor"}
			found = ts.Name.Name + " restates transaction.Transactor, naming Within " + iface.Method(0).Name()
		}
		if len(adopted) == 0 {
			continue
		}
		change := "Depend on " + strings.Join(adopted, " and ") + " directly and delete " + ts.Name.Name
		if own {
			change = "Depend on " + strings.Join(adopted, " and ") + " directly and leave " + ts.Name.Name + " the methods that are its own"
		}
		reportAt(pass, ts.Name.Pos(), found, Guidance{
			Design:    "The interface " + ts.Name.Name + " duplicates a contract the service adopted from components",
			Principle: "an adopted component contract already is the port, shared by every context",
			Change:    change,
		})
	}
}

// restatedContracts returns the adopted contracts whose methods iface declares itself, in the order of its methods, and whether it declares a method of its own beside them.
func restatedContracts(iface *types.Interface) (adopted []string, own bool) {
	for i := range iface.NumExplicitMethods() {
		method := iface.ExplicitMethod(i)
		name, ok := adoptedContracts[methodKey(method)]
		if !ok && restatesDispatcher(method) {
			name, ok = "event.Dispatcher", true
		}
		switch {
		case !ok:
			own = true
		case !slices.Contains(adopted, name):
			adopted = append(adopted, name)
		}
	}
	return adopted, own || iface.NumEmbeddeds() > 0
}

func methodKey(f *types.Func) string {
	return f.Name() + signatureKey(f.Signature())
}

// signatureKey writes sig with package paths and without parameter names, so signatures that types.Identical equates share one key.
func signatureKey(sig *types.Signature) string {
	var params []string
	for i := range sig.Params().Len() {
		t := sig.Params().At(i).Type()
		if sig.Variadic() && i == sig.Params().Len()-1 {
			params = append(params, "..."+typeKey(t.(*types.Slice).Elem()))
			continue
		}
		params = append(params, typeKey(t))
	}
	var results []string
	for i := range sig.Results().Len() {
		results = append(results, typeKey(sig.Results().At(i).Type()))
	}
	key := "(" + strings.Join(params, ", ") + ")"
	switch len(results) {
	case 0:
	case 1:
		key += " " + results[0]
	default:
		key += " (" + strings.Join(results, ", ") + ")"
	}
	return key
}

func typeKey(t types.Type) string {
	if sig, ok := types.Unalias(t).(*types.Signature); ok {
		return "func" + signatureKey(sig)
	}
	return types.TypeString(t, func(p *types.Package) string { return p.Path() })
}

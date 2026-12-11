package rules

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

var rpcThroughClient = Rule{
	ID:        "ddd/rpc-through-client",
	Kind:      KindDesign,
	Checks:    "a context calls an RPC contract through the `...Client` connect generates: the generated `...Handler` interface is named in transport, which implements it, and in the context root package, which registers it; `_test.go` files are exempt",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer:  customRule("ddd/rpc-through-client", "A context calls an RPC contract through its generated client.", checkRPCThroughClient),
}

func checkRPCThroughClient(pass *analysis.Pass, _ *project.Model, role project.Role) {
	if role.Area != project.AreaBusiness || role.Layer == project.LayerTransport || role.Layer == project.LayerRoot || pass.TypesInfo == nil {
		return
	}
	for _, f := range productionFiles(pass) {
		seen := map[types.Object]bool{}
		ast.Inspect(f, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			obj, ok := pass.TypesInfo.Uses[id].(*types.TypeName)
			if !ok || seen[obj] || !isGeneratedHandler(obj) {
				return true
			}
			seen[obj] = true
			client := strings.TrimSuffix(obj.Name(), "Handler") + "Client"
			reportAt(pass, id.Pos(), pass.Pkg.Name()+" names "+obj.Pkg().Name()+"."+obj.Name()+", the serving side of an RPC contract", Guidance{
				Design:    "The code calls the handler of a contract as a Go value, so the call skips what the contract's client carries: the interceptors, the Connect codes and the copy that keeps two models apart",
				Principle: "contexts meet through published contracts, served by a handler and called through a client",
				Change:    "Depend on " + obj.Pkg().Name() + "." + client + " in a Port adapter in infrastructure; when both contexts run in one process, build it with connect.NewClient(connectinprocess.New(server.Registry())), which reaches the registered handler without the listener",
			})
			return true
		})
	}
}

// isGeneratedHandler reports whether obj is the handler interface connect generates for a service.
func isGeneratedHandler(obj *types.TypeName) bool {
	iface, ok := obj.Type().Underlying().(*types.Interface)
	return ok && iface.NumMethods() > 0 && obj.Pkg() != nil && strings.HasSuffix(obj.Pkg().Name(), "connect") && strings.HasSuffix(obj.Name(), "Handler")
}

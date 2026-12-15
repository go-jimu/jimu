package rules

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

var noBareGoroutineInBusiness = Rule{
	ID:        "wiring/no-bare-goroutine-in-business",
	Kind:      KindDesign,
	Checks:    "`domain` and `application` packages (`*test` support packages exempt) run asynchronous work through `event`, `outbox`, `task` or supervised `lifecycle` components in `internal/pkg/runtime`, leaving `go` statements to `infrastructure`, `internal/pkg/runtime` and `cmd`",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer:  customRule("wiring/no-bare-goroutine-in-business", "Domain and application packages leave goroutine supervision to runtime components.", checkNoBareGoroutine),
}

func checkNoBareGoroutine(pass *analysis.Pass, _ *project.Model, role project.Role) {
	if role.Area != project.AreaBusiness || (role.Layer != project.LayerDomain && role.Layer != project.LayerApplication) || isTestSupport(pass.Pkg) {
		return
	}
	for _, f := range productionFiles(pass) {
		ast.Inspect(f, func(n ast.Node) bool {
			gs, ok := n.(*ast.GoStmt)
			if !ok {
				return true
			}
			reportAt(pass, gs.Pos(), "business package starts an unsupervised goroutine with go", Guidance{
				Design:    "An unsupervised goroutine bypasses lifecycle shutdown, panic recovery and retry durability",
				Principle: "background work belongs to event handlers, outbox, tasks or supervised lifecycle components in internal/pkg/runtime",
				Change:    "Dispatch a Domain Event, enqueue a task or move the background loop into a lifecycle.Runner under internal/pkg/runtime",
			})
			return true
		})
	}
}

var lifecycleContractShape = Rule{
	ID:        "lifecycle/contract-shape",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: project.ComponentsModule + "/lifecycle"},
	Checks:    "a component implements either `lifecycle.Service` or `lifecycle.Runner` exclusively, and constructors returning a `Service` or `Runner` leave goroutine startup to `Start` or `Run`",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapLifecycle},
	Scope:     ScopePackage,
	Analyzer:  customRule("lifecycle/contract-shape", "Lifecycle components implement Service or Runner and start goroutines in Start or Run.", checkLifecycleContract),
}

func checkLifecycleContract(pass *analysis.Pass, _ *project.Model, _ project.Role) {
	if pass.TypesInfo == nil || isTestSupport(pass.Pkg) {
		return
	}
	svc := importedInterface(pass.Pkg, "lifecycle.Service")
	runner := importedInterface(pass.Pkg, "lifecycle.Runner")
	if svc == nil && runner == nil {
		return
	}
	files := productionFiles(pass)
	for _, f := range files {
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.GenDecl:
				checkLifecycleTypeSpecs(pass, d, svc, runner)
			case *ast.FuncDecl:
				checkLifecycleConstructor(pass, d, svc, runner)
			}
		}
	}
}

func checkLifecycleTypeSpecs(pass *analysis.Pass, gd *ast.GenDecl, svc, runner *types.Interface) {
	if svc == nil || runner == nil {
		return
	}
	for _, spec := range gd.Specs {
		ts, ok := spec.(*ast.TypeSpec)
		if !ok {
			continue
		}
		obj, ok := pass.TypesInfo.Defs[ts.Name].(*types.TypeName)
		if !ok || types.IsInterface(obj.Type()) {
			continue
		}
		t := obj.Type()
		if implementsEither(t, svc) && implementsEither(t, runner) {
			reportAt(pass, ts.Name.Pos(), ts.Name.Name+" implements both lifecycle.Service and lifecycle.Runner", Guidance{
				Design: "A component implementing both Service and Runner has an ambiguous supervision model between Start and Run",
				Change: "Keep either Start+Shutdown (lifecycle.Service) or Run+Shutdown (lifecycle.Runner) according to the component's execution model",
			})
		}
	}
}

func checkLifecycleConstructor(pass *analysis.Pass, fd *ast.FuncDecl, svc, runner *types.Interface) {
	if fd.Recv != nil || fd.Body == nil || !strings.HasPrefix(fd.Name.Name, "New") {
		return
	}
	fn, ok := pass.TypesInfo.Defs[fd.Name].(*types.Func)
	if !ok {
		return
	}
	if !returnsLifecycleComponent(fn.Signature().Results(), svc, runner) {
		return
	}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.GoStmt:
			reportAt(pass, node.Pos(), fd.Name.Name+" starts a goroutine inside a lifecycle component constructor", Guidance{
				Design: "A goroutine launched in a constructor runs before lifecycle.Group starts the component and leaks when startup rolls back",
				Change: "Validate configuration in the constructor and launch background goroutines inside Start or Run",
			})
			return false
		}
		return true
	})
}

func returnsLifecycleComponent(results *types.Tuple, svc, runner *types.Interface) bool {
	for i := range results.Len() {
		t := results.At(i).Type()
		if isErrorType(t) {
			continue
		}
		if (svc != nil && implementsEither(t, svc)) || (runner != nil && implementsEither(t, runner)) {
			return true
		}
	}
	return false
}

func implementsEither(t types.Type, iface *types.Interface) bool {
	if iface == nil || t == nil {
		return false
	}
	return types.Implements(t, iface) || types.Implements(types.NewPointer(t), iface)
}

var noManualSpanInBusiness = Rule{
	ID:        "obs/no-manual-span-in-business",
	Kind:      KindDesign,
	Checks:    "application and transport leave tracing to the runtime: `go.opentelemetry.io/otel/*` is imported in infrastructure and `internal/pkg/runtime` (`arch/domain-denylist` reports domain; OTLP wire contracts under `go.opentelemetry.io/proto/*` are wire types); test support packages (`*test`) are exempt",
	Severity:  SeverityError,
	Mechanism: MechImport,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer: importPolicy("obs/no-manual-span-in-business", "Application and transport leave tracing to the runtime.", exceptTestSupport([]importRow{
		{
			from: inLayer(project.LayerApplication, project.LayerTransport),
			to: func(_ Source, t Target) bool {
				return t.Path == "go.opentelemetry.io/otel" || strings.HasPrefix(t.Path, "go.opentelemetry.io/otel/")
			},
			Guidance: Guidance{
				Design:    "Business orchestration or transport handlers depend directly on the OpenTelemetry SDK, duplicating runtime spans and coupling business code to a telemetry library",
				Principle: "infrastructure adapters and internal/pkg/runtime own tracing instrumentation while application and transport record business context through structured logs and observe contracts",
				Change:    "Move manual tracing instrumentation to an infrastructure adapter or internal/pkg/runtime, and log domain context with log/slog",
			},
		},
	}), nil),
}

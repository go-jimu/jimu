package rules

import (
	"path"

	"github.com/go-jimu/jimu/internal/project"
)

var genericNames = map[string]bool{
	"common": true, "shared": true, "util": true, "utils": true, "helper": true, "helpers": true, "misc": true, "models": true,
}

var entrypointAndRuntimeIsolation = Rule{
	ID:        "arch/entrypoint-and-runtime-isolation",
	Kind:      KindDesign,
	Checks:    "`cmd/*` and every package outside the contexts import context root packages, leaving a context's layers to the context; a test support package (`*test`) outside the contexts composes those layers as a `_test.go` file does; `cmd/*` imports `internal/jimu` too; `internal/jimu/*` serves every context and stays independent of business packages and of the contracts this module generates; it may use message contracts from other modules, such as an identity contract its issuer publishes, and an RPC contract from another module belongs to the context that serves or calls it",
	Severity:  SeverityError,
	Mechanism: MechImport,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer: importPolicy("arch/entrypoint-and-runtime-isolation", "Entry points assemble context modules; internal/jimu serves every context.", []importRow{
		{
			from: inArea(project.AreaCmd),
			to: func(_ Source, t Target) bool {
				return t.Role.Area == project.AreaBusiness && t.Role.Layer != project.LayerRoot
			},
			Guidance: Guidance{
				Design:    "The entry point reaches inside a context, so the context module is bypassed",
				Principle: "a context exposes itself to the entry point through its module",
				Change:    "Export what the entry needs from the context's fx.Module and add the module to the entry's module list",
			},
		},
		{
			from: func(s Source) bool { return unplaced(s.Role) && notTestSupport(s) },
			to: func(_ Source, t Target) bool {
				return t.Role.Area == project.AreaBusiness && t.Role.Context != "" && t.Role.Layer != project.LayerRoot
			},
			Guidance: Guidance{
				Design:    "A package outside the context reaches inside it, so the context's model has a second owner",
				Principle: "a context exposes itself to the rest of the service through its module and its published contracts",
				Change:    "Move the code into the layer of the context that owns the responsibility, or provide what the package needs from the context's fx.Module",
			},
		},
		{
			from: inArea(project.AreaRuntime),
			to: func(_ Source, t Target) bool {
				return t.Role.Area == project.AreaBusiness || t.Contract != nil && t.Role.Area != project.AreaExternal
			},
			Guidance: Guidance{
				Design:    "Shared runtime depends on one context, so context-specific code sits in the shared runtime",
				Principle: "internal/jimu is runtime that every context shares, and each context plugs into it from its module",
				Change:    "Keep the context-specific part in that context and let its module register it with internal/jimu",
			},
		},
		{
			from: inArea(project.AreaRuntime),
			to: func(_ Source, t Target) bool {
				return t.Contract != nil && t.Contract.RPC && t.Role.Area == project.AreaExternal
			},
			found: func(s Source, t Target) string {
				return s.Rel + " imports " + t.Path + ", an RPC contract from another module"
			},
			Guidance: Guidance{
				Design:    "Shared runtime serves or calls an RPC contract, so a collaboration one context owns sits in the shared runtime",
				Principle: "a context serves an RPC contract from its transport and reaches another service through a Port that its infrastructure adapts",
				Change:    "Move the code into the context that owns the collaboration: a handler in its transport that its module registers when the context serves the contract, or a Port it declares, implemented with the RPC client in its infrastructure, when it calls the contract",
			},
		},
	}, nil),
}

const pkgPrinciple = "internal/pkg holds generic code, which a service of any other business could use unchanged and every layer imports"

var pkgGeneric = Rule{
	ID:        "arch/pkg-generic",
	Kind:      KindDesign,
	Checks:    "`internal/pkg` holds generic code, which every layer imports. It imports what domain may: its own packages, value and algorithm libraries, and components `event`, `fsm`, `validation`; the contexts, `internal/jimu`, `cmd`, contracts, `go-jimu/contrib`, components runtime packages, fx, `database/sql`, database drivers, `net/http`, `log`, `log/slog` and storage, cache, Kafka, task queue, RPC, broker or OTel clients belong elsewhere. It alone reports an import of `internal/pkg`, so each finding there names one place to move the code. A full run also holds its exported types to names that every context's `domain` leaves free, since a name a domain declares belongs to that context's ubiquitous language; a test support package (`*test`) is exempt",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	Scope:     ScopeGlobal,
	Global:    &Global{Run: runPkgNamesOutsideDomain},
	Analyzer: withTypeNames(importPolicy("arch/pkg-generic", "internal/pkg holds generic code.", exceptTestSupport([]importRow{
		{
			from: inArea(project.AreaPkg),
			to: func(_ Source, t Target) bool {
				return t.Contract != nil || t.Role.Area != project.AreaExternal && t.Role.Area != project.AreaPkg
			},
			Guidance: Guidance{
				Design:    "Code every layer imports depends on a context, the runtime or a contract, so domain and application reach that through it",
				Principle: pkgPrinciple,
				Change:    "Move the package into internal/jimu when it runs or adapts something, or into the context that owns the concept, and keep in internal/pkg what stands on value and algorithm libraries alone",
			},
		},
		{
			from: inArea(project.AreaPkg),
			to: func(_ Source, t Target) bool {
				return t.Contract == nil && (blankDriver(t) || t.Is(project.CatLog, project.CatOTel, project.CatContrib, project.CatComponentsRuntime, project.CatSQL,
					project.CatHTTP, project.CatBroker, project.CatConnect, project.CatRPC, project.CatDI, project.CatDatabase, project.CatCache,
					project.CatKafka, project.CatTaskQueue))
			},
			found: func(s Source, t Target) string {
				return s.Rel + " imports " + t.Path + " (" + string(firstCategory(t)) + ")"
			},
			Guidance: Guidance{
				Design:    "Code every layer imports reaches a provider or the runtime's tools, so domain and application carry them in through it",
				Principle: pkgPrinciple,
				Change:    "Move the package into internal/jimu, where the runtime adapts providers, and leave in internal/pkg the interface and the code that stand on value and algorithm libraries alone",
			},
		},
	}), nil)),
}

var testCodeIsolation = Rule{
	ID:        "arch/test-code-isolation",
	Kind:      KindDesign,
	Checks:    "test code stays out of the service's entries: a test support package (a package whose directory name ends in `test`, such as `ordertest`, `mysqltest` or `net/http/httptest`), `testing` and the test libraries (testify, `go.uber.org/mock`, `golang/mock`, go-sqlmock, miniredis, testcontainers-go, goleak) are imported by `_test.go` files and test support packages alone; the rules that exempt test support packages rest on this",
	Severity:  SeverityError,
	Mechanism: MechImport,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer: importPolicy("arch/test-code-isolation", "Test code stays out of the service's entries.", []importRow{
		{
			from: notTestSupport,
			to:   toCategory(project.CatTestSupport, project.CatTestLibrary),
			Guidance: Guidance{
				Design:    "Code the service runs on imports test code, so an entry can reach code that the rules leave unchecked",
				Principle: "fixtures, fakes and assertions serve `_test.go` files and test support packages (`*test`), which stay outside every entry",
				Change:    "Move the code that needs the import into a `_test.go` file or a test support package, or rename the imported package when the service runs on it and its name only happens to end in `test`",
			},
		},
	}, nil),
}

var noGenericPackageNames = Rule{
	ID:        "arch/no-generic-package-names",
	Kind:      KindDesign,
	Checks:    "a context holds its root package and the layer packages `domain`, `application`, `infrastructure`, `transport`; packages below a layer carry the name of what they own rather than `common`, `shared`, `util`, `utils`, `helper`, `helpers`, `misc`, `models`",
	Severity:  SeverityError,
	Mechanism: MechImport,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer: importPolicy("arch/no-generic-package-names", "Every package names the responsibility it owns.", nil, []packageRow{
		{
			match: func(s Source) bool { return s.Role.Context != "" && s.Role.Layer == project.LayerUnknown },
			found: func(s Source) string { return "package " + s.Rel + " sits outside the context's layer packages" },
			Guidance: Guidance{
				Design:    "The package sits beside the context's layers, so the responsibility it carries lacks a layer",
				Principle: "a context is layered as its root package, domain, application, infrastructure and transport",
				Change:    "Place each type in the layer whose responsibility it carries, in a package below domain, application, infrastructure or transport named after that responsibility",
			},
		},
		{
			match: func(s Source) bool {
				return s.Role.Area != project.AreaGen && s.Rel != "" && genericNames[path.Base(s.Rel)]
			},
			found: func(s Source) string { return "package " + s.Rel + " has a generic name" },
			Guidance: Guidance{
				Design:    "The package is named after a kind of code, so the concept it owns is unnamed",
				Principle: "packages are named in the ubiquitous language after what they own",
				Change:    "Name the package after the concept or capability it provides, or merge its code into the packages that use it",
			},
		},
	}),
}

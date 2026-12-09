package rules

import (
	"path"
	"strings"

	"github.com/go-jimu/jimu/internal/project"
)

var genericNames = map[string]bool{
	"common": true, "shared": true, "util": true, "utils": true, "model": true, "models": true,
	"helper": true, "helpers": true, "misc": true, "base": true,
}

var entrypointAndPkgIsolation = Rule{
	ID:        "arch/entrypoint-and-pkg-isolation",
	Checks:    "`cmd/*` imports context root packages and `internal/pkg`; `internal/pkg/*` serves every context and stays independent of business packages and contracts",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechImport,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer: importPolicy("arch/entrypoint-and-pkg-isolation", "Entry points assemble context modules; internal/pkg serves every context.", []importRow{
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
			from: inArea(project.AreaPkg),
			to:   func(_ Source, t Target) bool { return t.Role.Area == project.AreaBusiness || t.Contract != nil },
			Guidance: Guidance{
				Design:    "Shared runtime depends on one context, so context-specific code sits in the shared runtime",
				Principle: "internal/pkg is runtime that every context shares, and each context plugs into it from its module",
				Change:    "Keep the context-specific part in that context and let its module (<ctx>.go) register it with internal/pkg",
			},
		},
	}, nil),
}

var noGenericPackageNames = Rule{
	ID:        "arch/no-generic-package-names",
	Checks:    "contexts hold the conventional layer packages; packages carry the name of what they own rather than `common`, `shared`, `utils`, `models`",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechImport,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer: importPolicy("arch/no-generic-package-names", "Every package names the responsibility it owns.", nil, []packageRow{
		{
			match: func(s Source) bool { return s.Role.Context != "" && !s.Role.Conventional() },
			found: func(s Source) string { return "package " + s.Rel + " sits outside the context's layer packages" },
			Guidance: Guidance{
				Design:    "The package sits beside the context's layers, so the responsibility it carries lacks a layer",
				Principle: "a context is layered as its module, domain, application, infrastructure and transport",
				Change:    "Place each type in the layer whose responsibility it carries, such as domain, application (query, task, eventhandler), infrastructure (publication) or transport (connectrpc, messagehandler, taskhandler)",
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

var forbiddenDeps = Rule{
	ID:          "arch/forbidden-deps",
	Engineering: true,
	Checks:      "imports use the maintained successor of a retired module, such as `github.com/samber/oops` for `github.com/pkg/errors`",
	Severity:    SeverityError,
	Stage:       StageExperimental,
	Mechanism:   MechImport,
	Cost:        CostSyntax,
	Scope:       ScopePackage,
	Analyzer: importPolicy("arch/forbidden-deps", "The service builds on the maintained successor of each retired module.", []importRow{
		{
			from:  func(Source) bool { return true },
			to:    toCategory(project.CatRetired),
			tests: true,
			found: func(s Source, t Target) string { return s.Rel + " imports " + t.Path + ", a retired module" },
			guide: func(_ Source, t Target) Guidance {
				repl := project.Replacement(t.Path)
				return Guidance{Design: "The service builds on " + repl + ", the maintained successor", Change: "Replace the import with " + repl}
			},
		},
	}, nil),
}

var noProdImportTestPkgs = Rule{
	ID:          "test/no-prod-import-test-pkgs",
	Engineering: true,
	Checks:      "`*test` support packages (`mysqltest`, `outboxtest`, `inboxtest`, `idempotencytest`, `transactiontest`) are imported from `_test.go` files",
	Severity:    SeverityError,
	Stage:       StageExperimental,
	Mechanism:   MechImport,
	Cost:        CostSyntax,
	Scope:       ScopePackage,
	Analyzer: importPolicy("test/no-prod-import-test-pkgs", "Test support packages serve tests only.", []importRow{
		{
			from: func(s Source) bool { return !strings.HasSuffix(path.Base(s.Path), "test") },
			to:   toCategory(project.CatTestSupport),
			found: func(s Source, t Target) string {
				return s.Rel + " (" + s.File + ") imports test support package " + t.Path
			},
			Guidance: Guidance{
				Design: "Test support packages serve _test.go files, keeping test doubles and containers out of the build",
				Change: "Move the code that needs the test support package into a _test.go file",
			},
		},
	}, nil),
}

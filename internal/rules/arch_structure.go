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
				Target: "Entry points import context modules (internal/business/<ctx>) and internal/pkg",
				Change: "export what the entry needs from the context's fx.Module and add that module to the entry's module list",
			},
		},
		{
			from: inArea(project.AreaPkg),
			to:   func(_ Source, t Target) bool { return t.Role.Area == project.AreaBusiness || t.Contract != nil },
			Guidance: Guidance{
				Target: "The shared runtime in internal/pkg serves every context",
				Change: "move the context-specific code into that context and let its module (<ctx>.go) register it with internal/pkg",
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
				Target: "A context holds its root module, domain, application (query, task, eventhandler), infrastructure (publication) and transport (connectrpc, messagehandler, taskhandler)",
				Change: "move each type into the layer whose responsibility it carries",
			},
		},
		{
			match: func(s Source) bool {
				return s.Role.Area != project.AreaGen && s.Rel != "" && genericNames[path.Base(s.Rel)]
			},
			found: func(s Source) string { return "package " + s.Rel + " has a generic name" },
			Guidance: Guidance{
				Target: "Package names state the capability or concept they own",
				Change: "rename the package after what it provides, or move its code into the packages that use it",
			},
		},
	}),
}

var forbiddenDeps = Rule{
	ID:        "arch/forbidden-deps",
	Checks:    "imports use the maintained successor of a retired module, such as `github.com/samber/oops` for `github.com/pkg/errors`",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechImport,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer: importPolicy("arch/forbidden-deps", "The service builds on the maintained successor of each retired module.", []importRow{
		{
			from:  func(Source) bool { return true },
			to:    toCategory(project.CatRetired),
			tests: true,
			found: func(s Source, t Target) string { return s.Rel + " imports " + t.Path + ", a retired module" },
			guide: func(_ Source, t Target) Guidance {
				repl := project.Replacement(t.Path)
				return Guidance{Target: "The service builds on " + repl, Change: "replace the import with " + repl}
			},
		},
	}, nil),
}

var noProdImportTestPkgs = Rule{
	ID:        "test/no-prod-import-test-pkgs",
	Checks:    "`*test` support packages (`mysqltest`, `outboxtest`, `inboxtest`, `idempotencytest`, `transactiontest`) are imported from `_test.go` files",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechImport,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer: importPolicy("test/no-prod-import-test-pkgs", "Test support packages serve tests only.", []importRow{
		{
			from: func(s Source) bool { return !strings.HasSuffix(path.Base(s.Path), "test") },
			to:   toCategory(project.CatTestSupport),
			found: func(s Source, t Target) string {
				return s.Rel + " (" + s.File + ") imports test support package " + t.Path
			},
			Guidance: Guidance{
				Target: "Test support packages serve _test.go files",
				Change: "move the code that needs the test support package into a _test.go file",
			},
		},
	}, nil),
}

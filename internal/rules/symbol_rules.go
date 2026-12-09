package rules

import (
	"go/ast"
	"path"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

func anywhere(Source) bool { return true }

var uuidV7Only = Rule{
	ID:        "ddd/uuid-v7-only",
	Checks:    "new IDs come from `uuid.NewV7()`, written `uuid.Must(uuid.NewV7())`, in place of `uuid.New()` or `NewString()`",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechSymbol,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Fix:       true,
	Analyzer: symbolPolicy("ddd/uuid-v7-only", "New identifiers are time-ordered UUIDv7.", []symbolRow{
		{
			match: known("uuid.New", "uuid.NewString"),
			where: anywhere,
			fix:   uuidV7Fix,
			Guidance: Guidance{
				Target: "New IDs are UUIDv7, ordered by creation time so primary-key inserts stay sequential",
				Change: "generate the ID with uuid.Must(uuid.NewV7())",
			},
		},
	}),
}

func uuidV7Fix(u symbolUse) []analysis.SuggestedFix {
	sel, ok := u.Expr.(*ast.SelectorExpr)
	if !ok || u.Call == nil || len(u.Call.Args) > 0 {
		return nil
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok {
		return nil
	}
	text := pkg.Name + ".Must(" + pkg.Name + ".NewV7())"
	if sel.Sel.Name == "NewString" {
		text += ".String()"
	}
	return []analysis.SuggestedFix{{
		Message:   "generate the ID with " + text,
		TextEdits: []analysis.TextEdit{{Pos: u.Call.Pos(), End: u.Call.End(), NewText: []byte(text)}},
	}}
}

func notTestSupport(s Source) bool { return !strings.HasSuffix(path.Base(s.Path), "test") }

var noRawDBInBusiness = Rule{
	ID:        "tx/no-raw-db-in-business",
	Checks:    "business code reaches the database through `*jimuxorm.DB` and `DB.Session(ctx)`; `*xorm.Engine`, `*sql.DB` and `*pgxpool.Pool` stay in `internal/pkg/database`",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechSymbol,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapTransaction},
	Scope:     ScopePackage,
	Analyzer: symbolPolicy("tx/no-raw-db-in-business", "Business code joins the caller's transaction through the DB wrapper.", []symbolRow{
		{
			match: known("xorm.Engine", "sql.DB", "pgxpool.Pool"),
			where: inArea(project.AreaBusiness),
			Guidance: Guidance{
				Target: "Business code reaches the database through the transaction-aware *jimuxorm.DB, so reads and writes join the caller's transaction",
				Change: "inject *jimuxorm.DB and query through db.Session(ctx)",
			},
		},
	}),
}

var appTransactorOnly = Rule{
	ID:        "tx/app-transactor-only",
	Checks:    "application depends on the `transaction.Transactor` port; the module provides `*transaction.Manager` behind it",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechSymbol,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapTransaction},
	Scope:     ScopePackage,
	Analyzer: symbolPolicy("tx/app-transactor-only", "Application depends on the Transactor port.", []symbolRow{
		{
			match: known("transaction.Manager"),
			where: inLayer(project.LayerApplication),
			Guidance: Guidance{
				Target: "Application depends on the transaction.Transactor port, which tests replace with a stub",
				Change: "declare the dependency as transaction.Transactor and let fx provide the *transaction.Manager as that interface",
			},
		},
	}),
}

var publisherPlacement = Rule{
	ID:        "message/publisher-placement",
	Checks:    "business code uses `message.Publisher` in `infrastructure/publication` and `infrastructure/*_acl.go`",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechSymbol,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapMessaging},
	Scope:     ScopePackage,
	Analyzer: symbolPolicy("message/publisher-placement", "Integration events leave a context through its publication package.", []symbolRow{
		{
			match: known("message.Publisher"),
			where: func(s Source) bool {
				return inArea(project.AreaBusiness)(s) && !inSub(project.LayerInfrastructure, "publication")(s) && !isACL(s)
			},
			Guidance: Guidance{
				Target: "A context publishes integration events from infrastructure/publication, translated from Domain Events by publish.Bind, and calls other services from infrastructure/*_acl.go",
				Change: "move the publishing code into infrastructure/publication and bind it with publish.Bind",
			},
		},
	}),
}

var noExecInfoInDomain = Rule{
	ID:        "task/no-exec-info-in-domain",
	Checks:    "`task.ExecutionInfoFromContext` feeds diagnostics in `transport/taskhandler` and `internal/pkg`; business decisions take their inputs from the task payload",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechSymbol,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapTasks},
	Scope:     ScopePackage,
	Analyzer: symbolPolicy("task/no-exec-info-in-domain", "Task execution info serves diagnostics.", []symbolRow{
		{
			match: known("task.ExecutionInfoFromContext"),
			where: func(s Source) bool {
				return inArea(project.AreaBusiness)(s) && !inSub(project.LayerTransport, "taskhandler")(s)
			},
			Guidance: Guidance{
				Target: "Execution info (attempt, queue, task ID) feeds logs in transport/taskhandler, and business decisions depend on the task payload alone",
				Change: "read it in the task handler for logging and carry business inputs in the payload",
			},
		},
	}),
}

var cqrsQueryReadOnly = Rule{
	ID:        "ddd/cqrs-query-read-only",
	Checks:    "`application/query` reads through its own query repository; Transactor, Dispatcher, idempotency Guard and domain Repositories belong to use cases",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechSymbol,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer: symbolPolicy("ddd/cqrs-query-read-only", "Queries read; use cases write.", []symbolRow{
		{
			match: eitherSymbol(known("transaction.Transactor", "event.Dispatcher", "idempotency.Guard"), domainRepository),
			where: inSub(project.LayerApplication, "query"),
			Guidance: Guidance{
				Target: "Query services read through a query repository declared in application/query and return read models",
				Change: "move the write into an application use case and give the query its own read repository",
			},
		},
	}),
}

var transportThinAdapter = Rule{
	ID:        "ddd/transport-thin-adapter",
	Checks:    "transport calls application use cases and queries, which own domain Repositories and the Transactor",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechSymbol,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer: symbolPolicy("ddd/transport-thin-adapter", "Transport adapts requests to application calls.", []symbolRow{
		{
			match: eitherSymbol(known("transaction.Transactor"), domainRepository),
			where: inLayer(project.LayerTransport),
			Guidance: Guidance{
				Target: "Transport maps a request to one application use case or query and maps the result back",
				Change: "call the application method that owns the repository and the transaction",
			},
		},
	}),
}

var noORMAutosync = Rule{
	ID:        "sql/no-orm-autosync",
	Checks:    "the schema comes from `migrations/<db>/schema.sql` and its patches; xorm `Sync`, `Sync2`, `SyncWithOptions`, `CreateTables` and `CreateTable` serve tests and test support packages",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechSymbol,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapXorm},
	Scope:     ScopePackage,
	Analyzer: symbolPolicy("sql/no-orm-autosync", "Migrations own the schema.", []symbolRow{
		{
			match: known("xorm.Engine.Sync", "xorm.Engine.Sync2", "xorm.Engine.SyncWithOptions", "xorm.Engine.CreateTables",
				"xorm.Session.Sync", "xorm.Session.Sync2", "xorm.Session.SyncWithOptions", "xorm.Session.CreateTable"),
			where: notTestSupport,
			Guidance: Guidance{
				Target: "The schema is migrations/<db>/schema.sql plus its patches, reviewed and applied by the migration step",
				Change: "put the table definition in schema.sql (and a patch for existing databases) and delete the call",
			},
		},
	}),
}

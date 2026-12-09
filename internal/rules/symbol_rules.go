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
	ID:          "ddd/uuid-v7-only",
	Checks:      "new IDs come from `uuid.NewV7()`, written `uuid.Must(uuid.NewV7())`, in place of `uuid.New()` or `NewString()`",
	Severity:    SeverityError,
	Stage:       StageExperimental,
	Mechanism:   MechSymbol,
	Cost:        CostTypes,
	Scope:       ScopePackage,
	Fix:         true,
	Engineering: true,
	Analyzer: symbolPolicy("ddd/uuid-v7-only", "New identifiers are time-ordered UUIDv7.", []symbolRow{
		{
			match: known("uuid.New", "uuid.NewString"),
			where: anywhere,
			fix:   uuidV7Fix,
			Guidance: Guidance{
				Design: "New IDs are UUIDv7, ordered by creation time so primary-key inserts stay sequential",
				Change: "Generate the ID with uuid.Must(uuid.NewV7())",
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
				Design:    "Business code holds a database handle outside the caller's transaction, so its reads and writes bypass the use case's unit of work",
				Principle: "a use case's transaction spans every write it makes",
				Change:    "Inject *jimuxorm.DB and query through db.Session(ctx), which joins the caller's transaction",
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
				Design:    "The use case depends on the transaction runtime, so the Transactor port between them is missing",
				Principle: "application depends on ports, and the composition root supplies implementations",
				Change:    "Depend on transaction.Transactor and let the context module provide *transaction.Manager as that interface",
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
				Design:    "Business code publishes integration messages itself, so the translation from Domain Events into the published language is missing",
				Principle: "a context publishes through its publication adapter, translated from Domain Events",
				Change:    "Raise a Domain Event and translate it into the integration message with publish.Bind in infrastructure/publication",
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
				Design:    "A business decision depends on how the task runs, so an input is missing from the task payload",
				Principle: "business decisions take business inputs, and execution info is diagnostics",
				Change:    "Carry the input in the task payload, and read execution info in transport/taskhandler for logs",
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
				Design:    "The query service holds write-side machinery, so reads and writes share one model",
				Principle: "queries read through their own query repository and return read models",
				Change:    "Give the write to an application use case, and let the query read through a query repository declared in application/query",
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
				Design:    "The handler orchestrates repositories or transactions, so the application use case that owns them is missing",
				Principle: "transport adapts one request to one application use case or query",
				Change:    "Expose the behaviour as an application use case or query and call it from the handler",
			},
		},
	}),
}

var noORMAutosync = Rule{
	ID:          "sql/no-orm-autosync",
	Checks:      "the schema comes from `migrations/<db>/schema.sql` and its patches; xorm `Sync`, `Sync2`, `SyncWithOptions`, `CreateTables` and `CreateTable` serve tests and test support packages",
	Severity:    SeverityError,
	Stage:       StageExperimental,
	Mechanism:   MechSymbol,
	Cost:        CostTypes,
	When:        []project.Capability{project.CapXorm},
	Scope:       ScopePackage,
	Engineering: true,
	Analyzer: symbolPolicy("sql/no-orm-autosync", "Migrations own the schema.", []symbolRow{
		{
			match: known("xorm.Engine.Sync", "xorm.Engine.Sync2", "xorm.Engine.SyncWithOptions", "xorm.Engine.CreateTables",
				"xorm.Session.Sync", "xorm.Session.Sync2", "xorm.Session.SyncWithOptions", "xorm.Session.CreateTable"),
			where: notTestSupport,
			Guidance: Guidance{
				Design: "The schema is migrations/<db>/schema.sql plus its patches, reviewed and applied by the migration step",
				Change: "Put the table definition in schema.sql, with a patch for existing databases, and remove the call",
			},
		},
	}),
}

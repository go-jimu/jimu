package rules

import (
	"go/types"
	"path"
	"strings"

	"github.com/go-jimu/jimu/internal/project"
)

func anywhere(Source) bool { return true }

func notTestSupport(s Source) bool { return !strings.HasSuffix(path.Base(s.Path), "test") }

var noRawDBInBusiness = Rule{
	ID:        "tx/no-raw-db-in-business",
	Kind:      KindDesign,
	Checks:    "business code reaches the database through `*jimuxorm.DB` and `DB.Session(ctx)`; `*xorm.Engine`, `*sql.DB` and `*pgxpool.Pool` stay in `internal/pkg/database`",
	Severity:  SeverityError,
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
	Kind:      KindDesign,
	Checks:    "application opens transactions through the `transaction.Transactor` port the module provides with `*transaction.Manager`; transport and domain use only the `transaction` package's error values, such as `ErrConflict` and `ErrOutcomeUnknown`",
	Severity:  SeverityError,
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
		{
			match: transactionMachinery,
			where: inLayer(project.LayerTransport, project.LayerDomain),
			Guidance: Guidance{
				Design:    "Transport or domain takes part in the transaction, so the use case that owns the unit of work is bypassed",
				Principle: "application owns each transaction, and the other layers read only its outcome",
				Change:    "Let an application use case open and run the transaction, and match the transaction package's error values to choose protocol codes",
			},
		},
	}),
}

func transactionMachinery(_ *project.Model, obj types.Object) (string, bool) {
	s, ok := symbolOf(obj)
	if !ok || s.Path != project.ComponentsModule+"/transaction" || isErrorValue(obj) || isSymbol(obj, "transaction.Transactor") {
		return "", false
	}
	return "transaction." + s.Name, true
}

func isErrorValue(obj types.Object) bool {
	v, ok := obj.(*types.Var)
	return ok && v.Parent() == v.Pkg().Scope() && types.Identical(v.Type(), types.Universe.Lookup("error").Type())
}

var publisherPlacement = Rule{
	ID:        "message/publisher-placement",
	Kind:      KindDesign,
	Checks:    "business code uses `message.Publisher` in infrastructure: `publication` and Port adapters",
	Severity:  SeverityError,
	Mechanism: MechSymbol,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapMessaging},
	Scope:     ScopePackage,
	Analyzer: symbolPolicy("message/publisher-placement", "Integration events leave a context through its publication package.", []symbolRow{
		{
			match: known("message.Publisher"),
			where: func(s Source) bool {
				return inArea(project.AreaBusiness)(s) && !inLayer(project.LayerInfrastructure)(s)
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
	Kind:      KindDesign,
	Checks:    "`task.ExecutionInfoFromContext` feeds diagnostics in `transport/taskhandler` and `internal/pkg`; business decisions take their inputs from the task payload",
	Severity:  SeverityError,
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
	Kind:      KindDesign,
	Checks:    "`application/query` reads through its own query repository; Transactor, Dispatcher, idempotency Guard and domain Repositories belong to use cases",
	Severity:  SeverityError,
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
	Kind:      KindDesign,
	Checks:    "transport calls application use cases and queries, which own domain Repositories and the Transactor",
	Severity:  SeverityError,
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
	ID:        "sql/no-orm-autosync",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: "./internal/pkg/database"},
	Checks:    "the schema comes from `migrations/<db>/schema.sql` and its patches; xorm `Sync`, `Sync2`, `SyncWithOptions`, `CreateTables` and `CreateTable` serve tests and test support packages",
	Severity:  SeverityError,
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
				Design: "The schema is migrations/<db>/schema.sql plus its patches, reviewed and applied by the migration step",
				Change: "Put the table definition in schema.sql, with a patch for existing databases, and remove the call",
			},
		},
	}),
}

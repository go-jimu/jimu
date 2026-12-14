package rules

import (
	"go/types"
	"strings"

	"github.com/go-jimu/jimu/internal/project"
	"golang.org/x/tools/go/analysis"
)

func anywhere(Source) bool { return true }

func notTestSupport(s Source) bool { return !project.IsTestSupport(s.Path) }

var noRawDBInBusiness = Rule{
	ID:        "tx/no-raw-db-in-business",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: "github.com/go-jimu/contrib/transaction/mysql"},
	GoDocIn:   func(m *project.Model) GoDoc { return GoDoc{Package: transactionAdapter(m).pkg} },
	Checks:    "business code reaches the database through the `DB` of the contrib transaction adapter (`*jimumysql.DB`, `*jimupgx.DB` or `*jimuxorm.DB`) and `DB.Session(ctx)`; `*xorm.Engine`, `*sql.DB`, `*sql.Conn`, `*sql.Tx`, `sql.Open`, `sql.OpenDB`, `otelsql.Open`, `otelsql.OpenDB`, `*pgxpool.Pool`, `*pgx.Conn` and `pgx.Connect` stay in `internal/pkg/runtime/database`",
	Severity:  SeverityError,
	Mechanism: MechSymbol,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapTransaction},
	Scope:     ScopePackage,
	Analyzer: func(m *project.Model) *analysis.Analyzer {
		return symbolPolicy("tx/no-raw-db-in-business", "Business code joins the caller's transaction through the DB wrapper.", []symbolRow{
			{
				match: known("xorm.Engine", "sql.DB", "sql.Conn", "sql.Tx", "sql.Open", "sql.OpenDB", "otelsql.Open", "otelsql.OpenDB", "pgxpool.Pool", "pgx.Conn", "pgx.Connect", "pgx.ConnectConfig"),
				where: inArea(project.AreaBusiness),
				Guidance: Guidance{
					Design: "Statements on this handle run on the connection pool outside the use case's transaction, so their writes commit even when the transaction rolls back",
					Change: "Inject *" + transactionAdapter(m).alias + ".DB and run each statement on db.Session(ctx), which joins the transaction ctx is in",
				},
			},
		})(m)
	},
}

type adapter struct {
	alias string
	pkg   string
}

// transactionAdapter returns the contrib transaction adapter the service uses, by its import alias and package: the mysql one when the service uses none.
func transactionAdapter(m *project.Model) adapter {
	for _, alias := range []string{"jimupgx", "jimuxorm", "jimumysql"} {
		if s, ok := project.LookupSymbol(alias + ".DB"); ok && (m.Uses(alias+".DB") || alias == "jimumysql") {
			return adapter{alias: alias, pkg: s.Path}
		}
	}
	return adapter{}
}

var appTransactorOnly = Rule{
	ID:        "tx/app-transactor-only",
	Kind:      KindDesign,
	Checks:    "application opens transactions through the `transaction.Transactor` port the module provides with `*transaction.Manager`, which its test support packages (`*test`) may hold; transport uses only the `transaction` package's error values, such as `ErrConflict` and `ErrOutcomeUnknown`, and leaves a `Transactor` it holds to `ddd/transport-thin-adapter`; domain leaves `transaction` to application (`arch/domain-denylist`)",
	Severity:  SeverityError,
	Mechanism: MechSymbol,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapTransaction},
	Scope:     ScopePackage,
	Analyzer: symbolPolicy("tx/app-transactor-only", "Application depends on the Transactor port.", []symbolRow{
		{
			match: known("transaction.Manager"),
			where: func(s Source) bool { return inLayer(project.LayerApplication)(s) && notTestSupport(s) },
			Guidance: Guidance{
				Design:    "The use case depends on the transaction runtime, so the Transactor port between them is missing",
				Principle: "application depends on ports, and the composition root supplies implementations",
				Change:    "Depend on transaction.Transactor and let the context module provide *transaction.Manager as that interface",
			},
		},
		{
			match: transactionMachinery,
			where: inLayer(project.LayerTransport),
			Guidance: Guidance{
				Design:    "Transport takes part in the transaction, so the use case that owns the unit of work is bypassed",
				Principle: "application owns each transaction, and transport reads only its outcome",
				Change:    "Let an application use case open and run the transaction, and match the transaction package's error values to choose protocol codes",
			},
		},
	}),
}

func transactionMachinery(_ *project.Model, obj types.Object) (string, bool) {
	s, ok := symbolOf(obj)
	if !ok || s.Path != project.ComponentsModule+"/transaction" || isErrorValue(obj) || s.Name == "Transactor" || strings.HasPrefix(s.Name, "Transactor.") {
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
	Checks:    "business code uses `message.Publisher` in infrastructure, and the context's root package passes one to the bindings it wires; application and domain leave `components/message` to infrastructure (`arch/core-no-contrib-or-sdk`, `arch/domain-denylist`)",
	Severity:  SeverityError,
	Mechanism: MechSymbol,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapMessaging},
	Scope:     ScopePackage,
	Analyzer: symbolPolicy("message/publisher-placement", "Integration events leave a context through infrastructure.", []symbolRow{
		{
			match: known("message.Publisher"),
			where: func(s Source) bool {
				return inArea(project.AreaBusiness)(s) && !inLayer(project.LayerInfrastructure, project.LayerRoot, project.LayerDomain, project.LayerApplication)(s)
			},
			Guidance: Guidance{
				Design:    "Business code publishes integration messages itself, so the translation from Domain Events into the published language is missing",
				Principle: "a context publishes through an infrastructure adapter, translated from Domain Events",
				Change:    "Raise a Domain Event and translate it into the integration message with publish.Bind in infrastructure",
			},
		},
	}),
}

var noExecInfoInDomain = Rule{
	ID:        "task/no-exec-info-in-domain",
	Kind:      KindDesign,
	Checks:    "`task.ExecutionInfoFromContext` feeds diagnostics in transport and `internal/pkg/runtime`; business decisions take their inputs from the task payload; domain leaves `components/task` to application (`arch/domain-denylist`)",
	Severity:  SeverityError,
	Mechanism: MechSymbol,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapTasks},
	Scope:     ScopePackage,
	Analyzer: symbolPolicy("task/no-exec-info-in-domain", "Task execution info serves diagnostics.", []symbolRow{
		{
			match: known("task.ExecutionInfoFromContext"),
			where: func(s Source) bool {
				return inArea(project.AreaBusiness)(s) && !inLayer(project.LayerTransport, project.LayerDomain)(s)
			},
			Guidance: Guidance{
				Design:    "A business decision depends on how the task runs, so an input is missing from the task payload",
				Principle: "business decisions take business inputs, and execution info is diagnostics",
				Change:    "Carry the input in the task payload, and read execution info in the transport handler for logs",
			},
		},
	}),
}

var cqrsQueryReadOnly = Rule{
	ID:        "ddd/cqrs-query-read-only",
	Kind:      KindDesign,
	Checks:    "`application/query` reads through its own query repository; Transactor, Dispatcher, idempotency Guard, task Enqueuer, the `message/inbox` types and domain Repositories belong to use cases",
	Severity:  SeverityError,
	Mechanism: MechSymbol,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer: symbolPolicy("ddd/cqrs-query-read-only", "Queries read; use cases write.", []symbolRow{
		{
			match: eitherSymbol(known("transaction.Transactor", "event.Dispatcher", "idempotency.Guard", "task.Enqueuer"), componentTypes("message/inbox"), domainRepository),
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
	GoDoc:     GoDoc{Package: "./internal/pkg/runtime/database"},
	Checks:    "the schema comes from `migrations/<db>/schema.sql` and its patches; xorm `Sync`, `Sync2`, `SyncWithOptions`, `CreateTables` and `CreateTable`, and the `CreateTable` of a contrib store, serve tests and test support packages",
	Severity:  SeverityError,
	Mechanism: MechSymbol,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapXorm, project.CapOutbox, project.CapIdempotency, project.CapInbox},
	Scope:     ScopePackage,
	Analyzer: symbolPolicy("sql/no-orm-autosync", "Migrations own the schema.", []symbolRow{
		{
			match: known("xorm.Engine.Sync", "xorm.Engine.Sync2", "xorm.Engine.SyncWithOptions", "xorm.Engine.CreateTables",
				"xorm.Session.Sync", "xorm.Session.Sync2", "xorm.Session.SyncWithOptions", "xorm.Session.CreateTable"),
			where: notTestSupport,
			Guidance: Guidance{
				Design: "ORM sync alters the database outside schema.sql and its reviewed patches, so the running schema drifts from the one the service declares",
				Change: "Put the table definition in schema.sql, with a patch for existing databases, and remove the call",
			},
		},
		{
			match: known(storeCreateTables()...),
			where: notTestSupport,
			Guidance: Guidance{
				Design: "The store creates its table outside schema.sql and its reviewed patches, so the running schema drifts from the one the service declares",
				Change: "Keep the store's table in schema.sql, with a patch for existing databases, and remove the call",
			},
		},
	}),
}

func storeCreateTables() []string {
	var names []string
	for _, store := range project.Stores() {
		names = append(names, store.Symbol+".CreateTable")
	}
	return names
}

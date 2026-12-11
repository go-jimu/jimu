package rules

import (
	"strings"

	"github.com/go-jimu/jimu/internal/project"
)

const componentsMessage = "github.com/go-jimu/components/message"

func within(path, prefix string) bool {
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

func anyOf(preds ...func(Source) bool) func(Source) bool {
	return func(s Source) bool {
		for _, p := range preds {
			if p(s) {
				return true
			}
		}
		return false
	}
}

func outside(allowed func(Source) bool) func(Source) bool {
	return func(s Source) bool {
		return s.Role.Area != project.AreaExternal && s.Role.Layer != project.LayerDomain && !allowed(s)
	}
}

func blankDriver(t Target) bool {
	return t.Blank && t.Is(project.CatDriver)
}

func inSub(layer project.Layer, sub string) func(Source) bool {
	return func(s Source) bool {
		return s.Role.Area == project.AreaBusiness && s.Role.Layer == layer && s.Role.Sub == sub
	}
}

const (
	placementPrinciple = "each provider is adapted in one place, behind a component contract or a port"
	contractPrinciple  = "a published contract is served by its owner and reached by others through their own adapters"
)

// coreGuidance guides an application or transport import of provider t towards the components contract and the layer that adapts the provider.
func coreGuidance(_ Source, t Target) Guidance {
	g := Guidance{
		Design:    "The use case or handler depends on a provider, so the contract between them is missing",
		Principle: "application and transport depend on contracts, and infrastructure and internal/jimu adapt providers to them",
		Change:    "Depend on the components interface the provider implements (such as transaction.Transactor or message.Publisher), or on an Application Port the use case declares, and let internal/jimu or infrastructure supply the adapter",
	}
	if t.Is(project.CatKafka, project.CatTaskQueue) {
		g.Change = "Depend on the components interface the client implements (message.Publisher and message.Bind for Kafka, task.Enqueuer and task.Bind for the task queue), and let a runtime module in internal/jimu supply the adapter"
	}
	return g
}

var coreNoContribOrSDK = Rule{
	ID:        "arch/core-no-contrib-or-sdk",
	Kind:      KindDesign,
	Checks:    "application and transport depend on components contracts: `go-jimu/contrib`, `database/sql`, database, cache and broker clients belong to infrastructure and `internal/jimu`, and Kafka and asynq clients (`contrib/message/kafka` and `contrib/task/asynq` included) to `internal/jimu` alone (`arch/provider-placement`, which also reports a database driver's blank import); application leaves `net/http`, `components/message` (except `message/inbox`) and `event/outbox/publish` to infrastructure",
	Severity:  SeverityError,
	Mechanism: MechImport,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer: importPolicy("arch/core-no-contrib-or-sdk", "Application and transport stay on component contracts.", []importRow{
		{
			from: inLayer(project.LayerApplication, project.LayerTransport),
			to: func(_ Source, t Target) bool {
				return !blankDriver(t) && t.Is(project.CatContrib, project.CatDatabase, project.CatSQL, project.CatKafka, project.CatTaskQueue, project.CatCache, project.CatBroker)
			},
			guide: coreGuidance,
		},
		{
			from: inLayer(project.LayerApplication),
			to:   toCategory(project.CatHTTP),
			Guidance: Guidance{
				Design:    "The use case calls another system over HTTP itself, so the Application Port for that system is missing",
				Principle: "application reaches other systems through Application Ports, and infrastructure adapters translate",
				Change:    "Declare an Application Port named after the system, with a method for each capability the use case needs (such as BillingPort with Authorize), and implement it with a Port adapter in infrastructure that makes the HTTP call",
			},
		},
		{
			from: inLayer(project.LayerApplication),
			to: func(_ Source, t Target) bool {
				return t.Recognised && (within(t.Path, componentsMessage) && !within(t.Path, componentsMessage+"/inbox") ||
					within(t.Path, "github.com/go-jimu/components/event/outbox/publish"))
			},
			Guidance: Guidance{
				Design:    "The use case publishes integration messages itself, so the domain event behind them is missing",
				Principle: "application dispatches domain events, and infrastructure translates them into the published language",
				Change:    "Raise a domain event from the aggregate, dispatch it in the use case, and bind its translation with publish.Bind in infrastructure",
			},
		},
	}, nil),
}

var runtimeOnly = func(s Source) bool {
	return outside(inArea(project.AreaRuntime))(s) && !inLayer(project.LayerApplication, project.LayerTransport)(s)
}

// exceptPkg returns rows with internal/pkg left out of their sources, which arch/pkg-generic reports.
func exceptPkg(rows []importRow) []importRow {
	out := make([]importRow, len(rows))
	for i, r := range rows {
		from := r.from
		r.from = func(s Source) bool { return s.Role.Area != project.AreaPkg && from(s) }
		out[i] = r
	}
	return out
}

// exceptTestSupport returns rows with test support packages (`*test`) left out of their sources.
func exceptTestSupport(rows []importRow) []importRow {
	out := make([]importRow, len(rows))
	for i, r := range rows {
		from := r.from
		r.from = func(s Source) bool { return notTestSupport(s) && from(s) }
		out[i] = r
	}
	return out
}

var providerPlacement = Rule{
	ID:        "arch/provider-placement",
	Kind:      KindDesign,
	Checks:    "each library kind sits in the layers that adapt it: storage and cache clients (xorm, pgx, mysql, redis) in infrastructure and `internal/jimu`; application reaches connect APIs through transport handlers and infrastructure Port adapters; fx in the context root package, `internal/jimu` and `cmd`; Kafka and asynq clients (`contrib/message/kafka` and `contrib/task/asynq` included), which components abstracts, in `internal/jimu` only; database drivers in `internal/jimu/database`; `internal/pkg` is left to `arch/pkg-generic`; test support packages (`*test`) are exempt",
	Severity:  SeverityError,
	Mechanism: MechImport,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer: importPolicy("arch/provider-placement", "Provider libraries live in the layers that adapt them.", exceptPkg(exceptTestSupport([]importRow{
		{
			from: runtimeOnly,
			to:   toCategory(project.CatKafka),
			Guidance: Guidance{
				Design:    "Kafka is reached outside internal/jimu, so a second adapter for the broker is forming",
				Principle: placementPrinciple,
				Change:    "Publish through message.Publisher and consume through message.Bind, which a runtime module in internal/jimu adapts to Kafka",
			},
		},
		{
			from: runtimeOnly,
			to:   toCategory(project.CatTaskQueue),
			Guidance: Guidance{
				Design:    "The task queue is reached outside internal/jimu, so a second adapter for it is forming",
				Principle: placementPrinciple,
				Change:    "Enqueue through task.Enqueuer and handle through task.Bind, which a runtime module in internal/jimu adapts to the queue",
			},
		},
		{
			from: func(s Source) bool {
				return s.Role.Area != project.AreaExternal && (s.Role.Area != project.AreaRuntime || !within(s.Role.Sub, "database")) && s.Role.Layer != project.LayerDomain
			},
			to: func(_ Source, t Target) bool { return blankDriver(t) },
			Guidance: Guidance{
				Design:    "A database driver registers itself outside internal/jimu/database, so a second place opens the database",
				Principle: placementPrinciple + "; internal/jimu/database opens the database the service runs on",
				Change:    "Let internal/jimu/database import the driver and provide the connection every repository shares",
			},
		},
		{
			from: func(s Source) bool {
				return outside(anyOf(inLayer(project.LayerInfrastructure), inArea(project.AreaRuntime)))(s) && !inLayer(project.LayerApplication, project.LayerTransport)(s)
			},
			to: toCategory(project.CatDatabase, project.CatCache),
			Guidance: Guidance{
				Design:    "A storage client is used outside the repositories and runtime modules that adapt it, so a second adapter for the store is forming",
				Principle: placementPrinciple + "; storage is adapted in infrastructure repositories and internal/jimu",
				Change:    "Configure and open the client in the internal/jimu runtime module of the store, such as internal/jimu/database, and reach its data through a domain repository or query port that an infrastructure repository implements",
			},
		},
		{
			from: inLayer(project.LayerApplication),
			to:   toCategory(project.CatConnect),
			Guidance: Guidance{
				Design:    "The use case serves or calls a connect API itself, so the handler or Port adapter for it is missing",
				Principle: placementPrinciple + "; transport serves protocols, and infrastructure adapters call other systems",
				Change:    "Serve the contract from a handler in transport, or call it from a Port adapter in infrastructure behind an Application Port",
			},
		},
		{
			from: outside(anyOf(inLayer(project.LayerRoot), inArea(project.AreaRuntime, project.AreaCmd))),
			to:   toCategory(project.CatDI),
			Guidance: Guidance{
				Design:    "Code outside the composition root wires itself",
				Principle: "the context root package, internal/jimu and cmd compose the service",
				Change:    "Keep the constructor a plain function and provide it from the context module with fx.Provide",
			},
		},
	})), nil),
}

// servesRPC reports whether s is the transport or root package of the context that owns the contract of t, or of any context when the service has no context of that name and so serves or calls a contract another module defines.
func servesRPC(s Source, t Target) bool {
	return (s.Role.Context == t.Contract.Context || t.Foreign) && (s.Role.Layer == project.LayerTransport || s.Role.Layer == project.LayerRoot)
}

var contractVisibility = Rule{
	ID:        "arch/contract-visibility",
	Kind:      KindDesign,
	Checks:    "private and public contracts in the owner's transport and root package and in other contexts' infrastructure, and one of a context the service lacks, which another module defines, also in the transport and root package of the context that serves it; integration contracts in the owner's infrastructure and in other contexts' transport and infrastructure; task contracts in the owner's application and transport; external contracts named outside `<ctx>.<audience>.v<N>` in transport, infrastructure and the root package; `cmd` uses any contract",
	Severity:  SeverityError,
	Mechanism: MechImport,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer: importPolicy("arch/contract-visibility", "Each contract is used where its audience reaches the service.", []importRow{
		{
			from: func(s Source) bool { return inContext(s) && s.Role.Layer != project.LayerDomain },
			to: func(s Source, t Target) bool {
				c := t.Contract
				if c == nil || (c.Audience != project.AudiencePrivate && c.Audience != project.AudiencePublic) {
					return false
				}
				return !servesRPC(s, t) && (s.Role.Layer != project.LayerInfrastructure || s.Role.Context == c.Context)
			},
			found: contractFound,
			Guidance: Guidance{
				Design:    "The contract reaches past its boundary adapter, so the translation into this context's model is missing",
				Principle: contractPrinciple,
				Change:    "Translate the contract into application types in the owner's transport, or call it from a Port adapter in infrastructure behind a Port the calling context owns",
			},
		},
		{
			from: func(s Source) bool { return inContext(s) && s.Role.Layer != project.LayerDomain },
			to: func(s Source, t Target) bool {
				c := t.Contract
				if c == nil || c.Audience != project.AudienceIntegration {
					return false
				}
				own := s.Role.Context == c.Context && s.Role.Layer == project.LayerInfrastructure
				other := s.Role.Context != c.Context && (s.Role.Layer == project.LayerTransport || s.Role.Layer == project.LayerInfrastructure)
				return !own && !other
			},
			found: contractFound,
			Guidance: Guidance{
				Design:    "The integration contract reaches past its boundary adapter, so the translation at that boundary is missing",
				Principle: contractPrinciple + "; the owner publishes from infrastructure, and others consume in transport or read it in infrastructure",
				Change:    "Translate the domain event into the contract in the owner's infrastructure, or handle the message in transport and call an application use case",
			},
		},
		{
			from: func(s Source) bool { return inContext(s) && s.Role.Layer != project.LayerDomain },
			to: func(s Source, t Target) bool {
				c := t.Contract
				if c == nil || c.Audience != project.AudienceTask || c.Context != s.Role.Context {
					return false
				}
				return s.Role.Layer != project.LayerApplication && s.Role.Layer != project.LayerTransport
			},
			found: contractFound,
			Guidance: Guidance{
				Design:    "The task contract travels beyond the use case that enqueues it and the handler that decodes it, so the task boundary of the context is leaking",
				Principle: "a task contract is enqueued by its context's application and handled by its transport",
				Change:    "Build the payload in the application use case that enqueues it, decode it in the transport handler, and pass application or domain types everywhere else",
			},
		},
		{
			from: func(s Source) bool {
				return inContext(s) && s.Role.Layer != project.LayerTransport && s.Role.Layer != project.LayerInfrastructure &&
					s.Role.Layer != project.LayerDomain && s.Role.Layer != project.LayerRoot
			},
			to:    func(_ Source, t Target) bool { return t.Contract != nil && !t.Contract.Conventional() },
			found: contractFound,
			Guidance: Guidance{
				Design:    "Application speaks an external contract, so the translation into this context's model is missing",
				Principle: contractPrinciple,
				Change:    "Translate the external contract into application types in transport or a Port adapter in infrastructure, and bind it in the context module",
			},
		},
	}, nil),
}

func contractFound(s Source, t Target) string {
	return s.Rel + " (" + s.File + ") imports " + t.Path + ", contract " + t.Contract.ProtoPackage
}

package rules

import (
	"strings"

	"github.com/go-jimu/jimu/internal/project"
)

const componentsMessage = "github.com/go-jimu/components/message"

func within(path, prefix string) bool {
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

func inPkg(subs ...string) func(Source) bool {
	return func(s Source) bool {
		if s.Role.Area != project.AreaPkg {
			return false
		}
		for _, sub := range subs {
			if within(s.Role.Sub, sub) {
				return true
			}
		}
		return false
	}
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
		placed := s.Role.Area == project.AreaBusiness || s.Role.Area == project.AreaPkg || s.Role.Area == project.AreaCmd
		return placed && s.Role.Layer != project.LayerDomain && !allowed(s)
	}
}

func isModuleFile(s Source) bool {
	return s.Role.Area == project.AreaBusiness && s.Role.Layer == project.LayerRoot && s.File == s.Role.Context+".go"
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

var coreGuidance = Guidance{
	Design:    "The use case or handler depends on a provider, so the contract between them is missing",
	Principle: "application and transport depend on contracts, and infrastructure and internal/pkg adapt providers to them",
	Change:    "Depend on the components interface the provider implements (such as transaction.Transactor or message.Publisher), or on an Application Port the use case declares, and let internal/pkg or infrastructure supply the adapter",
}

var coreNoContribOrSDK = Rule{
	ID:        "arch/core-no-contrib-or-sdk",
	Checks:    "application and transport depend on components contracts, leaving `go-jimu/contrib` and storage, messaging or task drivers to infrastructure and `internal/pkg`; application leaves `net/http` to infrastructure Port adapters, and `components/message` (except `message/inbox`) and `event/outbox/publish` to `infrastructure/publication`",
	Severity:  SeverityError,
	Mechanism: MechImport,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer: importPolicy("arch/core-no-contrib-or-sdk", "Application and transport stay on component contracts.", []importRow{
		{
			from:     inLayer(project.LayerApplication, project.LayerTransport),
			to:       toCategory(project.CatContrib, project.CatDatabase, project.CatSQL, project.CatKafka, project.CatTaskQueue, project.CatBroker),
			Guidance: coreGuidance,
		},
		{
			from: inLayer(project.LayerApplication),
			to:   toCategory(project.CatHTTP),
			Guidance: Guidance{
				Design:    "The use case calls another system over HTTP itself, so the Application Port for that system is missing",
				Principle: "application reaches other systems through Application Ports, and infrastructure adapters translate",
				Change:    "Name what the use case needs from the system as an Application Port (such as PaymentPort) and implement it with a Port adapter in infrastructure that makes the HTTP call",
			},
		},
		{
			from: inLayer(project.LayerApplication),
			to: func(_ Source, t Target) bool {
				return within(t.Path, componentsMessage) && !within(t.Path, componentsMessage+"/inbox") ||
					within(t.Path, "github.com/go-jimu/components/event/outbox/publish")
			},
			Guidance: Guidance{
				Design:    "The use case publishes integration messages itself, so the domain event behind them is missing",
				Principle: "application dispatches domain events, and infrastructure/publication translates them into the published language",
				Change:    "Raise a domain event from the aggregate, dispatch it in the use case, and bind its translation with publish.Bind in infrastructure/publication",
			},
		},
	}, nil),
}

var providerPlacement = Rule{
	ID:        "arch/provider-placement",
	Checks:    "kafka/franz-go live in `internal/pkg/messagebus`; asynq/redis in `internal/pkg/task`; xorm/pgx/mysql in infrastructure and `internal/pkg/database`; connect servers in `transport/connectrpc` and `internal/pkg/connectrpc`, clients in infrastructure; fx in `<context>.go`, `internal/pkg`, `cmd`",
	Severity:  SeverityError,
	Mechanism: MechImport,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer: importPolicy("arch/provider-placement", "Provider libraries live in the one place that adapts them.", []importRow{
		{
			from: func(s Source) bool {
				return outside(inPkg("messagebus"))(s) && !inLayer(project.LayerApplication, project.LayerTransport)(s)
			},
			to: toCategory(project.CatKafka),
			Guidance: Guidance{
				Design:    "Kafka is reached outside internal/pkg/messagebus, so a second adapter for the broker is forming",
				Principle: placementPrinciple,
				Change:    "Publish through message.Publisher and consume through message.Bind, which internal/pkg/messagebus adapts to Kafka",
			},
		},
		{
			from: func(s Source) bool {
				return outside(inPkg("task"))(s) && !inLayer(project.LayerApplication, project.LayerTransport)(s)
			},
			to: toCategory(project.CatTaskQueue),
			Guidance: Guidance{
				Design:    "The task queue is reached outside internal/pkg/task, so a second adapter for it is forming",
				Principle: placementPrinciple,
				Change:    "Enqueue through task.Enqueuer and handle through task.Bind, which internal/pkg/task adapts to asynq",
			},
		},
		{
			from: func(s Source) bool {
				return outside(anyOf(inLayer(project.LayerInfrastructure), inPkg("database")))(s) && !inLayer(project.LayerApplication, project.LayerTransport)(s)
			},
			to: toCategory(project.CatDatabase),
			Guidance: Guidance{
				Design:    "Data access happens outside a repository, so the repository port for it is missing",
				Principle: placementPrinciple + "; persistence is adapted in infrastructure repositories and internal/pkg/database",
				Change:    "Name the data the code needs as a domain repository or query port and implement it in an infrastructure repository",
			},
		},
		{
			from: outside(anyOf(inSub(project.LayerTransport, "connectrpc"), inPkg("connectrpc"), inLayer(project.LayerInfrastructure), inArea(project.AreaCmd))),
			to:   toCategory(project.CatConnect),
			Guidance: Guidance{
				Design:    "A connect server or client sits outside its adapter, so the handler or Port adapter for it is missing",
				Principle: placementPrinciple + "; transport serves protocols, and infrastructure adapters call other systems",
				Change:    "Serve the contract from a handler in transport/connectrpc, or call it from a Port adapter in infrastructure behind a Domain-owned or Application Port",
			},
		},
		{
			from: outside(anyOf(isModuleFile, inArea(project.AreaPkg, project.AreaCmd))),
			to:   toCategory(project.CatDI),
			Guidance: Guidance{
				Design:    "Code outside the composition root wires itself",
				Principle: "the context module (<ctx>.go), internal/pkg and cmd compose the service",
				Change:    "Keep the constructor a plain function and provide it from <ctx>.go with fx.Provide",
			},
		},
	}, nil),
}

func ownsRPC(s Source, c *project.Contract) bool {
	return s.Role.Context == c.Context && (s.Role.Layer == project.LayerTransport || s.Role.Layer == project.LayerRoot)
}

var contractVisibility = Rule{
	ID:        "arch/contract-visibility",
	Checks:    "private/public contracts live in the owning context's transport and module and in other contexts' infrastructure; integration in the owner's `publication` and others' messagehandler and infrastructure; task in the owner's `application/task` and taskhandler; unconventionally named external contracts in transport, infrastructure and the context module that binds them; `cmd` uses any contract",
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
				return !ownsRPC(s, c) && (s.Role.Layer != project.LayerInfrastructure || s.Role.Context == c.Context)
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
				own := s.Role.Context == c.Context && inSub(project.LayerInfrastructure, "publication")(s)
				other := s.Role.Context != c.Context && (inSub(project.LayerTransport, "messagehandler")(s) || s.Role.Layer == project.LayerInfrastructure)
				return !own && !other
			},
			found: contractFound,
			Guidance: Guidance{
				Design:    "The integration contract reaches past its boundary adapter, so the translation at that boundary is missing",
				Principle: contractPrinciple + "; the owner publishes from infrastructure/publication, and others consume in transport/messagehandler or send from a Port adapter",
				Change:    "Translate the domain event into the contract in the owner's publication, or handle the message in transport/messagehandler and call an application use case",
			},
		},
		{
			from: func(s Source) bool { return inContext(s) && s.Role.Layer != project.LayerDomain },
			to: func(s Source, t Target) bool {
				c := t.Contract
				if c == nil || c.Audience != project.AudienceTask || c.Context != s.Role.Context {
					return false
				}
				return !inSub(project.LayerApplication, "task")(s) && !inSub(project.LayerTransport, "taskhandler")(s)
			},
			found: contractFound,
			Guidance: Guidance{
				Design:    "The task contract travels beyond its builder and its handler, so the task boundary of the context is leaking",
				Principle: "a task contract is built in application/task and decoded in transport/taskhandler of its own context",
				Change:    "Build the payload in application/task, decode it in transport/taskhandler, and pass application types everywhere else",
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

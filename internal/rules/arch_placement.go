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

func isACL(s Source) bool {
	return s.Role.Area == project.AreaBusiness && s.Role.Layer == project.LayerInfrastructure && strings.HasSuffix(s.File, "_acl.go")
}

func isModuleFile(s Source) bool {
	return s.Role.Area == project.AreaBusiness && s.Role.Layer == project.LayerRoot && s.File == s.Role.Context+".go"
}

func inSub(layer project.Layer, sub string) func(Source) bool {
	return func(s Source) bool {
		return s.Role.Area == project.AreaBusiness && s.Role.Layer == layer && s.Role.Sub == sub
	}
}

var coreGuidance = Guidance{
	Target: "Application and transport depend on go-jimu component contracts, which internal/pkg and infrastructure implement",
	Change: "depend on the components interface, such as transaction.Transactor or message.Publisher, and let internal/pkg provide the adapter",
}

var coreNoContribOrSDK = Rule{
	ID:        "arch/core-no-contrib-or-sdk",
	Checks:    "application and transport depend on components contracts, leaving `go-jimu/contrib` and storage, messaging or task drivers to infrastructure and `internal/pkg`; application leaves `net/http` to infrastructure ACLs, and `components/message` (except `message/inbox`) and `event/outbox/publish` to `infrastructure/publication`",
	Severity:  SeverityError,
	Stage:     StageExperimental,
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
				Target: "Application reaches other systems through ports it declares",
				Change: "declare a port and implement the HTTP call in an infrastructure ACL (<other>_acl.go)",
			},
		},
		{
			from: inLayer(project.LayerApplication),
			to: func(_ Source, t Target) bool {
				return within(t.Path, componentsMessage) && !within(t.Path, componentsMessage+"/inbox") ||
					within(t.Path, "github.com/go-jimu/components/event/outbox/publish")
			},
			Guidance: Guidance{
				Target: "Application raises domain events, and infrastructure/publication translates them into integration messages",
				Change: "dispatch a domain event from the use case and bind its translation with publish.Bind in infrastructure/publication",
			},
		},
	}, nil),
}

var providerPlacement = Rule{
	ID:        "arch/provider-placement",
	Checks:    "kafka/franz-go live in `internal/pkg/messagebus`; asynq/redis in `internal/pkg/task`; xorm/pgx/mysql in infrastructure and `internal/pkg/database`; connect servers in `transport/connectrpc` and `internal/pkg/connectrpc`, clients in infrastructure ACLs; fx in `<context>.go`, `internal/pkg`, `cmd`",
	Severity:  SeverityError,
	Stage:     StageExperimental,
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
				Target: "Kafka clients live in internal/pkg/messagebus",
				Change: "publish through message.Publisher and consume through message.Bind, which internal/pkg/messagebus wires to Kafka",
			},
		},
		{
			from: func(s Source) bool {
				return outside(inPkg("task"))(s) && !inLayer(project.LayerApplication, project.LayerTransport)(s)
			},
			to: toCategory(project.CatTaskQueue),
			Guidance: Guidance{
				Target: "Task queue and Redis clients live in internal/pkg/task",
				Change: "enqueue through task.Enqueuer and handle through task.Bind, which internal/pkg/task wires to asynq",
			},
		},
		{
			from: func(s Source) bool {
				return outside(anyOf(inLayer(project.LayerInfrastructure), inPkg("database")))(s) && !inLayer(project.LayerApplication, project.LayerTransport)(s)
			},
			to: toCategory(project.CatDatabase),
			Guidance: Guidance{
				Target: "Database drivers and ORMs live in infrastructure and internal/pkg/database",
				Change: "move the data access into an infrastructure repository behind a domain or query port",
			},
		},
		{
			from: outside(anyOf(inSub(project.LayerTransport, "connectrpc"), inPkg("connectrpc"), isACL, inArea(project.AreaCmd))),
			to:   toCategory(project.CatConnect),
			Guidance: Guidance{
				Target: "Connect servers live in transport/connectrpc and internal/pkg/connectrpc, and connect clients in infrastructure ACLs (<other>_acl.go)",
				Change: "move the handler into transport/connectrpc, or the client call into an <other>_acl.go file in infrastructure",
			},
		},
		{
			from: outside(anyOf(isModuleFile, inArea(project.AreaPkg, project.AreaCmd))),
			to:   toCategory(project.CatDI),
			Guidance: Guidance{
				Target: "Dependency injection lives in the context module (<ctx>.go), internal/pkg and cmd",
				Change: "keep the constructor a plain function and register it in <ctx>.go with fx.Provide",
			},
		},
	}, nil),
}

func ownsRPC(s Source, c *project.Contract) bool {
	return s.Role.Context == c.Context && (s.Role.Layer == project.LayerTransport || s.Role.Layer == project.LayerRoot)
}

var contractVisibility = Rule{
	ID:        "arch/contract-visibility",
	Checks:    "private/public contracts live in the owning context's transport and module and in other contexts' ACL; integration in the owner's `publication` and others' messagehandler; task in the owner's `application/task` and taskhandler; unconventionally named external contracts in transport, infrastructure and the context module that binds them; `cmd` uses any contract",
	Severity:  SeverityError,
	Stage:     StageExperimental,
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
				return !ownsRPC(s, c) && (!isACL(s) || s.Role.Context == c.Context)
			},
			found: contractFound,
			Guidance: Guidance{
				Target: "A private or public contract is served by its own context's transport and called from other contexts' ACLs (infrastructure/<other>_acl.go)",
				Change: "map the contract to application types in transport, or call it from an <other>_acl.go file in infrastructure",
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
				other := s.Role.Context != c.Context && inSub(project.LayerTransport, "messagehandler")(s)
				return !own && !other
			},
			found: contractFound,
			Guidance: Guidance{
				Target: "An integration contract is published from its own context's infrastructure/publication and consumed in other contexts' transport/messagehandler",
				Change: "translate the domain event in infrastructure/publication, or handle the message in transport/messagehandler and call an application use case",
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
				Target: "A task contract is built in its context's application/task and handled in transport/taskhandler",
				Change: "build the payload in application/task and decode it in transport/taskhandler",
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
				Target: "Contracts named outside <ctx>.<private|public|integration|task>.v<N> are used in transport and infrastructure and bound in the context module",
				Change: "map the external contract to application types in transport or infrastructure",
			},
		},
	}, nil),
}

func contractFound(s Source, t Target) string {
	return s.Rel + " (" + s.File + ") imports " + t.Path + ", contract " + t.Contract.ProtoPackage
}

package rules

import (
	"github.com/go-jimu/jimu/internal/project"
)

func inArea(areas ...project.Area) func(Source) bool {
	return func(s Source) bool {
		for _, a := range areas {
			if s.Role.Area == a {
				return true
			}
		}
		return false
	}
}

func inLayer(layers ...project.Layer) func(Source) bool {
	return func(s Source) bool {
		if s.Role.Area != project.AreaBusiness {
			return false
		}
		for _, l := range layers {
			if s.Role.Layer == l {
				return true
			}
		}
		return false
	}
}

func inContext(s Source) bool {
	return s.Role.Area == project.AreaBusiness && s.Role.Context != ""
}

func sameContextLayer(layers ...project.Layer) func(Source, Target) bool {
	return func(s Source, t Target) bool {
		if t.Role.Area != project.AreaBusiness || t.Role.Context != s.Role.Context {
			return false
		}
		for _, l := range layers {
			if t.Role.Layer == l {
				return true
			}
		}
		return false
	}
}

func toArea(areas ...project.Area) func(Source, Target) bool {
	return func(_ Source, t Target) bool {
		for _, a := range areas {
			if t.Role.Area == a {
				return true
			}
		}
		return false
	}
}

func toCategory(cats ...project.Category) func(Source, Target) bool {
	return func(_ Source, t Target) bool { return t.Is(cats...) }
}

func toContract(_ Source, t Target) bool {
	return t.Contract != nil
}

var contextIsolation = Rule{
	ID:        "arch/context-isolation",
	Checks:    "`internal/business/<A>` reaches `<B>` through `<B>`'s published contracts; `<B>`'s packages and task contract stay inside `<B>`",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechImport,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer: importPolicy("arch/context-isolation", "Bounded contexts reach each other only through published contracts.", []importRow{
		{
			from: inContext,
			to: func(s Source, t Target) bool {
				return t.Role.Area == project.AreaBusiness && t.Role.Context != "" && t.Role.Context != s.Role.Context
			},
			Guidance: Guidance{
				Target: "A context reaches another context through that context's published contracts",
				Change: "call its private or public contract from an ACL in infrastructure (<other>_acl.go), or handle its integration messages in transport/messagehandler",
			},
		},
		{
			from: inContext,
			to: func(s Source, t Target) bool {
				return t.Contract != nil && t.Contract.Audience == project.AudienceTask && t.Contract.Context != s.Role.Context
			},
			Guidance: Guidance{
				Target: "A task contract belongs to the context that enqueues and handles it",
				Change: "ask the owning context to schedule the work through its private contract or an integration message",
			},
		},
	}, nil),
}

var layerDirection = Rule{
	ID:        "arch/layer-direction",
	Checks:    "dependencies point inward: domain imports its own domain; application imports domain and its ports; transport imports application and domain; infrastructure imports domain and application",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechImport,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer: importPolicy("arch/layer-direction", "Dependencies inside a context point inward, towards domain.", []importRow{
		{
			from: inLayer(project.LayerDomain),
			to:   sameContextLayer(project.LayerRoot, project.LayerApplication, project.LayerInfrastructure, project.LayerTransport, project.LayerUnknown),
			Guidance: Guidance{
				Target: "Domain depends only on its own domain packages",
				Change: "move the needed type into domain, or declare a port in domain that the outer layer implements",
			},
		},
		{
			from: inLayer(project.LayerApplication),
			to:   sameContextLayer(project.LayerInfrastructure, project.LayerTransport),
			Guidance: Guidance{
				Target: "Application depends on domain and on ports it declares",
				Change: "declare a port in application or domain and implement it in infrastructure",
			},
		},
		{
			from: inLayer(project.LayerApplication),
			to:   toArea(project.AreaPkg),
			Guidance: Guidance{
				Target: "Application depends on domain and go-jimu component contracts",
				Change: "declare a port for the runtime capability and implement it in infrastructure, or receive a components interface through the context module",
			},
		},
		{
			from: inLayer(project.LayerTransport),
			to:   sameContextLayer(project.LayerInfrastructure),
			Guidance: Guidance{
				Target: "Transport depends on application and domain",
				Change: "expose the behaviour as an application use case or query and call that",
			},
		},
		{
			from: inLayer(project.LayerTransport),
			to:   toArea(project.AreaPkg),
			Guidance: Guidance{
				Target: "Transport depends on application, domain and its contracts",
				Change: "take the runtime dependency in the context module (<ctx>.go) and hand the handler application services",
			},
		},
		{
			from: inLayer(project.LayerInfrastructure),
			to:   sameContextLayer(project.LayerTransport),
			Guidance: Guidance{
				Target: "Infrastructure implements domain and application ports",
				Change: "move the shared code into application or domain",
			},
		},
	}, nil),
}

var domainPort = Guidance{
	Target: "Domain imports only its own packages and value libraries",
	Change: "move the call behind a domain port implemented in infrastructure",
}

var domainDenylist = Rule{
	ID:        "arch/domain-denylist",
	Checks:    "domain imports its own packages, value and algorithm libraries, and components `event`, `fsm`, `validation`; contracts, `go-jimu/contrib`, `internal/pkg`, components runtime packages, `database/sql`, `net/http`, `log`, `log/slog` and RPC, ORM, broker, DI or OTel SDKs belong to outer layers",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechImport,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer: importPolicy("arch/domain-denylist", "Domain holds business rules and value types only.", []importRow{
		{from: inLayer(project.LayerDomain), to: toArea(project.AreaPkg), Guidance: Guidance{
			Target: domainPort.Target,
			Change: "declare a port in domain and implement it with the runtime in infrastructure",
		}},
		{from: inLayer(project.LayerDomain), to: toContract, Guidance: Guidance{
			Target: domainPort.Target,
			Change: "map the contract to domain types in transport or infrastructure and pass those inward",
		}},
		{from: inLayer(project.LayerDomain), to: toArea(project.AreaOther, project.AreaCmd, project.AreaGen), Guidance: Guidance{
			Target: domainPort.Target,
			Change: "move the value type into domain, or reach the code through a domain port",
		}},
		{from: inLayer(project.LayerDomain), to: toCategory(project.CatLog), Guidance: Guidance{
			Target: domainPort.Target,
			Change: "return errors or raise domain events and let application or infrastructure log them",
		}},
		{from: inLayer(project.LayerDomain), to: toCategory(project.CatOTel), Guidance: Guidance{
			Target: domainPort.Target,
			Change: "record spans and metrics in transport or infrastructure",
		}},
		{from: inLayer(project.LayerDomain), to: toCategory(project.CatDI), Guidance: Guidance{
			Target: domainPort.Target,
			Change: "register the domain constructors in the context module (<ctx>.go)",
		}},
		{
			from: inLayer(project.LayerDomain),
			to: func(_ Source, t Target) bool {
				return !t.Is(project.CatTestSupport) && t.Is(project.CatContrib, project.CatComponentsRuntime, project.CatSQL,
					project.CatHTTP, project.CatDatabase, project.CatKafka, project.CatTaskQueue, project.CatBroker, project.CatConnect, project.CatRPC)
			},
			found: func(s Source, t Target) string {
				return s.Rel + " imports " + t.Path + " (" + string(firstCategory(t)) + ")"
			},
			Guidance: domainPort,
		},
	}, nil),
}

func firstCategory(t Target) project.Category {
	if len(t.Categories) == 0 {
		return ""
	}
	return t.Categories[0]
}

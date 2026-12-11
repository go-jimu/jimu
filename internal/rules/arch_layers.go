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

// unplaced reports whether r is a package of the module outside cmd, internal/pkg/runtime, internal/pkg, the generated code and every context.
func unplaced(r project.Role) bool {
	return r.Area == project.AreaOther || r.Area == project.AreaBusiness && r.Context == ""
}

// outsideTestSupport returns to without the imports a test support package (`*test`) makes of another test support package.
func outsideTestSupport(to func(Source, Target) bool) func(Source, Target) bool {
	return func(s Source, t Target) bool {
		return to(s, t) && (notTestSupport(s) || !t.Is(project.CatTestSupport))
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

func otherTask(s Source, t Target) bool {
	return t.Contract != nil && t.Contract.Audience == project.AudienceTask && t.Contract.Context != s.Role.Context
}

const (
	contextPrinciple = "bounded contexts keep their models private and meet through published contracts"
	inwardPrinciple  = "dependencies point inward, towards the domain model"
	domainPrinciple  = "domain expresses business capabilities and rules in its own language"
)

var contextIsolation = Rule{
	ID:        "arch/context-isolation",
	Kind:      KindDesign,
	Checks:    "`internal/business/<A>` reaches `<B>` through `<B>`'s published contracts; `<B>`'s packages and task contract stay inside `<B>`",
	Severity:  SeverityError,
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
				Design:    "This context borrows the other context's model, so the published contract between them is missing",
				Principle: contextPrinciple,
				Change:    "Name what this context needs as a Domain-owned or Application Port and implement it with a Port adapter in infrastructure over the other context's private or public contract, or react to the other context's integration messages in transport",
			},
		},
		{
			from: inContext,
			to:   otherTask,
			Guidance: Guidance{
				Design:    "This context schedules work the other context owns, so a request through the owner's contract is missing",
				Principle: contextPrinciple + "; a task contract is internal to the context that enqueues and handles it",
				Change:    "Ask the owning context for the outcome through its private contract or an integration message, and let it enqueue its own task",
			},
		},
	}, nil),
}

var layerDirection = Rule{
	ID:        "arch/layer-direction",
	Kind:      KindDesign,
	Checks:    "dependencies point inward: domain imports its own domain; application imports domain; transport and infrastructure import them and also `internal/pkg/runtime` and `internal/pkg/clients`; every layer imports the other packages of `internal/pkg` (`arch/pkg-shared` holds a layer to what they import); of the module's own packages, a context's layers and its root package import the context, `internal/pkg` and contracts alone, and its infrastructure and transport also a package outside the service's homes, which `arch/program-boundary` holds to the wire contract of another program (`arch/domain-denylist` reports domain); a test support package (`*test`) in application imports the test support packages of `internal/pkg/runtime` too; `arch/no-generic-package-names` reports a context package beside the layers once, at its package clause",
	Severity:  SeverityError,
	Mechanism: MechImport,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer: importPolicy("arch/layer-direction", "Dependencies inside a context point inward, towards domain.", []importRow{
		{
			from: inLayer(project.LayerDomain),
			to:   sameContextLayer(project.LayerRoot, project.LayerApplication, project.LayerInfrastructure, project.LayerTransport),
			Guidance: Guidance{
				Design:    "Domain depends on how it is used or stored, so a domain type or port is missing",
				Principle: inwardPrinciple,
				Change:    "Model the concept the domain needs as a domain type, or name the capability as a Domain-owned Port that infrastructure implements",
			},
		},
		{
			from: inLayer(project.LayerApplication),
			to:   sameContextLayer(project.LayerInfrastructure, project.LayerTransport),
			Guidance: Guidance{
				Design:    "The use case depends on an adapter, so the Application Port the use case owns is missing",
				Principle: inwardPrinciple + "; application owns the Application Ports its use cases need",
				Change:    "Declare the capability as an Application Port (a repository in domain), implement it in infrastructure, and provide it from the context module",
			},
		},
		{
			from: inLayer(project.LayerApplication),
			to:   toArea(project.AreaClients),
			Guidance: Guidance{
				Design:    "The use case speaks another system's language through its client, so the Application Port for that system is missing",
				Principle: inwardPrinciple + "; application reaches other systems through Application Ports, and infrastructure adapters translate",
				Change:    "Declare an Application Port named after the system, with a method for each capability the use case needs, and implement it in infrastructure with the client, mapping the client's types to the context's own",
			},
		},
		{
			from: inLayer(project.LayerApplication),
			to:   outsideTestSupport(toArea(project.AreaRuntime)),
			Guidance: Guidance{
				Design:    "The use case depends on a runtime implementation, so the contract between them is missing",
				Principle: inwardPrinciple + "; the composition root supplies implementations",
				Change:    "Depend on the components interface the runtime provides (such as transaction.Transactor), or on an Application Port the use case declares, and let the context module inject it; a component the use case calls directly, such as a clock, lives in internal/pkg beside the runtime, and the command carries what transport read from a runtime module",
			},
		},
		{
			from: inLayer(project.LayerTransport),
			to:   sameContextLayer(project.LayerInfrastructure),
			Guidance: Guidance{
				Design:    "The handler reaches past the use case into an adapter, so an application use case or query is missing",
				Principle: inwardPrinciple + "; transport adapts a protocol to application",
				Change:    "Expose the behaviour as an application use case or query and call it from the handler",
			},
		},
		{
			from: inLayer(project.LayerInfrastructure),
			to:   sameContextLayer(project.LayerTransport),
			Guidance: Guidance{
				Design:    "Two adapters share a concept that sits in one of them",
				Principle: inwardPrinciple + "; adapters depend on application and domain",
				Change:    "Model the shared concept in application or domain, where both adapters reach it",
			},
		},
		{
			from: inLayer(project.LayerRoot, project.LayerApplication, project.LayerInfrastructure, project.LayerTransport),
			to: func(s Source, t Target) bool {
				if t.Contract != nil {
					return false
				}
				adapter := s.Role.Layer == project.LayerInfrastructure || s.Role.Layer == project.LayerTransport
				return t.Role.Area == project.AreaCmd || unplaced(t.Role) && !adapter
			},
			Guidance: Guidance{
				Design:    "The context depends on code outside every context and internal/pkg, so a concept the contexts share is missing an owner",
				Principle: "contexts share components through internal/pkg and business concepts through contracts, each owns the rest of its code, and its adapters alone read the wire contract of another program",
				Change:    "Move a business concept into the context that owns it and reach it through that context's contract, what the process starts into a module of internal/pkg/runtime, and a component several packages reuse, such as a clock, into internal/pkg; reach another program of the module from a Port adapter in infrastructure",
			},
		},
	}, nil),
}

var domainPort = Guidance{
	Design:    "The domain model describes how a capability is reached instead of what the business needs, so a port is missing",
	Principle: domainPrinciple,
	Change:    "Declare a Domain-owned Port named after the authority, with a method for each capability the domain needs (such as a Billing Port with Authorize), implement it with a Port adapter or repository in infrastructure, and inject it",
}

var domainUseCase = Guidance{
	Design:    "The domain model coordinates go-jimu runtime, such as a transaction, a task or a message, so the use case that orchestrates it is missing",
	Principle: domainPrinciple + "; application orchestrates",
	Change:    "Let an application use case coordinate the runtime around the domain calls, and keep the domain decisions in domain methods",
}

var domainDenylist = Rule{
	ID:        "arch/domain-denylist",
	Kind:      KindDesign,
	Checks:    "domain imports its own packages, the shared components of `internal/pkg`, value and algorithm libraries, and components `event`, `fsm`, `validation`; contracts, `go-jimu/contrib`, `internal/pkg/runtime`, `internal/pkg/clients`, components runtime packages, `database/sql`, `net/http`, `log`, `log/slog` and RPC, ORM, broker, DI or OTel SDKs belong to outer layers; a file that uses the values alone of `net/http` (`Header`, `Cookie`, `Request`, `Response`, the status and method constants) or of `log/slog` (`Value`, `Attr`, `LogValuer` and their constructors) is free; a test support package (`*test`) in domain imports the test support packages of `internal/pkg/runtime`; `arch/context-isolation` reports another context's task contract",
	Severity:  SeverityError,
	Mechanism: MechImport,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer: importPolicy("arch/domain-denylist", "Domain holds business rules and value types only.", []importRow{
		{from: inLayer(project.LayerDomain), to: outsideTestSupport(toArea(project.AreaRuntime, project.AreaClients)), Guidance: Guidance{
			Design:    "Domain depends on a runtime implementation or another system's client, so the business capability it needs lacks a port",
			Principle: domainPrinciple,
			Change:    "Declare a Domain-owned Port named after the authority, with a method for each capability the domain needs, and implement it with the runtime module or the client in infrastructure; a component domain calls directly, such as a clock, lives in internal/pkg beside them",
		}},
		{from: inLayer(project.LayerDomain), to: func(s Source, t Target) bool { return toContract(s, t) && !otherTask(s, t) }, Guidance: Guidance{
			Design:    "Domain speaks a contract's published language, so the translation into domain terms is missing",
			Principle: domainPrinciple,
			Change:    "Model the concept as a domain type and translate the contract into it in transport or a Port adapter in infrastructure",
		}},
		{from: inLayer(project.LayerDomain), to: func(s Source, t Target) bool {
			return toArea(project.AreaOther, project.AreaCmd, project.AreaGen)(s, t) && !otherTask(s, t)
		}, Guidance: Guidance{
			Design:    "Domain borrows a concept from code outside the model, so that concept is missing from the domain",
			Principle: domainPrinciple,
			Change:    "Model the concept as a domain value type, or name the capability as a Domain-owned Port implemented in infrastructure",
		}},
		{from: inLayer(project.LayerDomain), to: toCategory(project.CatLog), Guidance: Guidance{
			Design:    "Domain reports through a logger, so the outcome it observes lacks a business name",
			Principle: domainPrinciple,
			Change:    "Name the outcome as a domain error or a domain event, and let application or infrastructure log it",
		}},
		{from: inLayer(project.LayerDomain), to: toCategory(project.CatOTel), Guidance: Guidance{
			Design:    "Domain carries telemetry, a technical concern of the adapters around it",
			Principle: domainPrinciple,
			Change:    "Record spans and metrics in transport or infrastructure, around the domain calls",
		}},
		{from: inLayer(project.LayerDomain), to: toCategory(project.CatDI), Guidance: Guidance{
			Design:    "Domain wires itself, so the composition root's work sits inside the model",
			Principle: domainPrinciple + "; the context module composes it",
			Change:    "Provide the domain constructors from the context module",
		}},
		{
			from: inLayer(project.LayerDomain),
			to: func(_ Source, t Target) bool {
				return !t.Is(project.CatTestSupport) && t.Is(project.CatContrib, project.CatComponentsRuntime, project.CatSQL,
					project.CatHTTP, project.CatDatabase, project.CatKafka, project.CatTaskQueue, project.CatCache, project.CatBroker, project.CatConnect, project.CatRPC)
			},
			found: func(s Source, t Target) string {
				return s.Rel + " imports " + t.Path + " (" + string(firstCategory(t)) + ")"
			},
			guide: func(_ Source, t Target) Guidance {
				if t.Is(project.CatComponentsRuntime) {
					return domainUseCase
				}
				return domainPort
			},
		},
	}, nil),
}

func firstCategory(t Target) project.Category {
	if len(t.Categories) == 0 {
		return ""
	}
	return t.Categories[0]
}

# Layers and dependency direction

Each context under `internal/business/<ctx>` has domain, application,
infrastructure and transport, composed in its module `<ctx>.go`;
`internal/pkg` is the runtime every context shares. Dependencies point
inward: domain states the business, application orchestrates over ports,
infrastructure and transport adapt providers and protocols. Components
contracts such as `transaction.Transactor` are the runtime ports.

## arch/layer-direction

An import against the inward direction shows a concept or port in the wrong
layer. Which layer owns what the import reaches for? A business concept
becomes a domain type, a capability a port that infrastructure implements.

## arch/domain-denylist

Domain importing a driver, client, logger, contract or `internal/pkg`
describes how something happens instead of what the business needs. Which
capability is the import standing in for? Name it as a domain port, translate
contracts at the edge, and turn log lines into domain errors or events.

## arch/core-no-contrib-or-sdk

Application or transport importing `go-jimu/contrib` or a driver ties a use
case to one provider. Which components contract already names this
capability? Depend on it; an HTTP call becomes an Application Port with its
adapter in infrastructure, and an
outgoing message becomes a domain event that `infrastructure/publication`
translates.

## arch/provider-placement

Each provider has one home (see Checks); an import elsewhere is a second
adapter forming. Which existing adapter should this code go through?

## arch/entrypoint-and-pkg-isolation

`cmd` reaching into a layer package, or `internal/pkg` importing a context,
puts context-specific code into shared wiring. Which context owns it? Export
it from that context's module, which registers it with the runtime.

## arch/no-generic-package-names

A `common`, `shared`, `utils` or `models` package, or a package beside the
layer packages, collects code without an owning concept. Which concept or
layer owns each piece? Name the package after that concept, or place each
piece in its layer.

## ddd/transport-thin-adapter

A handler holding a Repository or the Transactor runs business flow beside the
use case. Which use case is the request asking for? Give the flow an
application method or an `application/query` read.

## ddd/handler-single-delegation

A handler calling a second Application or Query method is orchestrating. What
single operation does the request stand for? Name it as one Application
method that also returns what the response needs.

## ddd/port-no-lifecycle-methods

`Start`, `Close` or `Shutdown` on a port leaks an adapter's runtime into a
business capability. Who owns the connection behind the port? The runtime:
register it in `internal/pkg` with `pkg.Contribute` or an fx hook.

## ddd/interface-compile-assertion

An adapter whose `New*` returns its concrete type, or that lacks
`var _ Port = (*impl)(nil)`, has drifted from the generated shape; follow the
generated adapters in the same context.

## ddd/no-wrapper-for-adopted-contracts

A local interface restating `Within`, `Publish` or `Enqueue` duplicates an
adopted port. Does the use case need more than that method? Use the
components interface directly when it needs exactly that; fakes and `tx/*`
rules recognise its symbol.

## wiring/context-module-shape

A context without `<ctx>.go` declaring `fx.Module("business.<ctx>", ...)`, or
without `application/application.go`, has drifted from the generated shape;
follow the module `jimu add` generated.

## wiring/handlers-bound-in-module

A handler that `<ctx>.go` provides and leaves out of every `fx.Invoke`
registration has drifted from the generated wiring; bind it as the generated
handlers are bound.

## lifecycle/last-in-fx-options

`pkg.Lifecycle` comes after every module in the entry's fx options, as
`jimu new` generates it, so every handler is bound before the runtimes start.

## lifecycle/no-go-or-init-in-business

A `go` statement or `init()` in `internal/business` runs outside the service
lifecycle, so shutdown neither drains nor reports it. Is this business logic,
or a runtime it uses? Contribute it as a runtime with `pkg.Contribute` and a
unique `Runtime.Name`; set up state in constructors.

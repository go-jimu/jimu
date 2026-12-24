# Layers and dependency direction

Each context under `internal/business/<ctx>` has domain, application,
infrastructure and transport, composed by the `fx.Module` of its root
package. `internal/pkg` holds what the contexts reuse: the runtime every
context shares in `runtime`, the clients of other systems in `clients`,
and components such as a clock in packages of their own. Dependencies
point inward: domain states the business, application orchestrates over
ports, infrastructure and transport adapt providers and protocols.
Components contracts such as `transaction.Transactor` are the runtime
ports. Rules judge a package by its layer and by what its code does, so
packages below a layer are named after what they own.

## arch/layer-direction

An import against the inward direction shows a concept or port in the wrong
layer. Which layer owns what the import reaches for? A business concept
becomes a domain type, a capability a port that infrastructure implements.
A context importing a package outside the contexts and `internal/pkg`
shares code that lacks an owner: a business concept moves into its
context, what the process starts into `internal/pkg/runtime`, a component
such as a clock into `internal/pkg`. Infrastructure and transport also
import the wire contract of another program of the module
(`arch/program-boundary`).
Application importing a client under `internal/pkg/clients` speaks that
system's language in a use case: declare an Application Port and map the
client's types in its adapter (see `arch/clients-library`).
Application importing `internal/pkg/runtime` for a value, such as the caller a
runtime module put in the context, reads what transport should pass:
transport reads it and the command carries the context's own type:

```go
// transport
person, _ := identity.PersonFrom(ctx)
err := h.app.CancelOrder(ctx, application.CancelOrder{OrderID: id, By: domain.CustomerID(person.ID)})
```

## arch/domain-denylist

Domain importing a driver, client, logger, contract or `internal/pkg/runtime`
describes how something happens instead of what the business needs. Which
capability is the import standing in for? Name it as a domain port (see
`ports`), translate contracts at the edge, and turn log lines into domain
errors or events.
The rule reads what a file uses of `net/http` and `log/slog`, which hold
values beside the code that does IO. A domain whose business is HTTP, or a
value that prints itself redacted, uses the values and is free:

```go
// domain: values of net/http and log/slog
func Route(h http.Header, method string) int {
	if method == http.MethodGet && h.Get("X-Tenant") != "" {
		return http.StatusOK
	}
	return http.StatusForbidden
}

func (Secret) LogValue() slog.Value { return slog.StringValue("[redacted]") }
```

`http.Client`, `http.Handler`, `slog.Info` and the rest of the two packages
do the IO, and the file that uses one is reported with its name. The call
itself belongs behind a Port: the domain decides with the values, and an
adapter in infrastructure sends the request.

## arch/core-no-contrib-or-sdk

Application or transport importing `go-jimu/contrib`, a driver or a cache
client ties a use case to one provider. Which components contract already
names this capability? Depend on it; an HTTP call becomes an Application
Port with its adapter in infrastructure (see `ports`), and an outgoing
message becomes a domain event that an infrastructure publication
translates (`go tool jimu add capability messaging --context <ctx>` prints
the code).

## arch/provider-placement

Each provider has one home (see Checks); an import elsewhere is a second
adapter forming. Which existing adapter should this code go through?

## arch/entrypoint-and-runtime-isolation

`cmd` or any package outside a context reaching into a layer package, or
`internal/pkg/runtime` importing a context, puts context-specific code into shared
wiring. Which context owns it? Export
it from that context's module, which registers it with the runtime. A
message contract from another module, such as the identity contract its
issuer publishes, is the runtime's to use; an RPC contract from another
module belongs to the context that serves it from transport or calls it
through a Port adapter in infrastructure.

## arch/pkg-shared

`internal/pkg` holds what the service's packages reuse and decides nothing
for the business. `runtime` and `clients` have sections of their own; this
rule is about the other packages, which the service names: a clock the
tests replace, decimal arithmetic, response helpers two transports share.
Is this a shared component, or a business concept under a general name? A
component's names lie outside every context's ubiquitous language and only
an engineer would ask to change it. `Money`, with its rounding and
currencies, is a domain type that wraps the arithmetic, one per context
that has the concept, as each context declares its own `Actor`:

```go
// internal/pkg/decimal
type Amount struct {
	units int64
	scale int8
}

// internal/business/order/domain
type Money struct {
	amount   decimal.Amount
	currency Currency
}
```

A layer that imports a component is held to what the component imports, so
which layers may use one follows from its imports and from nothing else.
Domain and application import a clock or `decimal`; a helper built on
`http.Client` serves transport and infrastructure, and a domain or
application package that imports it is reported at that import, as if it
imported `net/http`:

```go
// internal/pkg/httpx imports net/http and uses http.Client
// internal/business/order/application
import "example.com/shop/internal/pkg/httpx" // reported: application reaches net/http through it
```

Which layer needs the capability? Outer layers import the helper as it is.
A use case that needs it declares an Application Port, and an adapter in
infrastructure calls the helper.

A component is a library: it exports a constructor and a module of
`internal/pkg/runtime` provides the value the process has one of. A
finding about fx moves that one declaration and leaves the package where
it is. An interface declared here is a component rather than a Port, so a
call on it may sit inside `Within`:

```go
// internal/pkg/clock
type Clock interface{ Now() time.Time }

func NewSystem() Clock { return system{} }

// internal/business/order/application
type Application struct {
	clock clock.Clock
}

// internal/pkg/runtime/module.go
fx.Provide(clock.NewSystem)
```

That holds while the implementations stand beside the interface. A
function of a runtime module, a client or an adapter that returns such an
interface puts a provider behind it, and a call inside a transaction would
then wait on another system. Does the capability need a provider, as a
distributed lock or a sequence from a store does? Then it is a Port: each
context that needs it declares it in its own terms, and its adapter uses
the runtime module or the client:

```go
// internal/business/order/application
type ReservationPort interface {
	Hold(ctx context.Context, order domain.OrderID) (release func(), err error)
}

// internal/business/order/infrastructure
type reservations struct{ redis *redis.Client }

func NewReservations(c *redis.Client) application.ReservationPort { return reservations{redis: c} }
```

## arch/clients-library

`internal/pkg/clients/<system>` holds a client of another system that has a
model of its own, such as a payment provider or a code host, which the
adapters of several contexts use. It speaks that system's language: wire
types, signing, token exchange, calls. Whose words are these, the system's
or a context's? The system's stay here, a name such as the provider's
`Refund` included; a context's own type and every decision, such as when
to refund, stay in the context. Each context declares its Port and maps
the client's types in infrastructure, as it would map a generated
contract:

```go
// internal/pkg/clients/payments: the provider's language
type Client struct{ /* credential, http.Client */ }

func New(o Option) *Client
func (c *Client) Refund(ctx context.Context, r RefundRequest) (Refund, error)

// internal/pkg/runtime/module.go: the one instance, with the credential
fx.Provide(payments.New)

// internal/business/billing/application
type PaymentPort interface {
	Refund(ctx context.Context, invoice domain.InvoiceID, amount domain.Money) error
}

// internal/business/billing/infrastructure: the translation
type paymentAdapter struct{ client *payments.Client }

func (a paymentAdapter) Refund(ctx context.Context, invoice domain.InvoiceID, amount domain.Money) error {
	_, err := a.client.Refund(ctx, payments.RefundRequest{Reference: invoice.String(), Cents: amount.Cents()})
	return oops.Wrap(err)
}
```

A client imports libraries, shared components and other clients. A
database, cache or broker client stays with the runtime module that opens
it: what passes through those is the service's own, where a system reached
from here has its own model.

## arch/clients-shared

A client under `internal/pkg/clients` that one context imports is that
context's adapter to the system, sitting where every context shares it.
Who owns the relationship to the system? When one context does and the
others go through it, the client lives in that context's infrastructure,
beside the adapter that uses it. When each context has its own dealings
with the system, each declares its Port and the client stays shared; the
finding goes away with the second context's adapter. Lint reads who
imports the client, and the design decides who owns the relationship, so
this rule is a warning.

## arch/program-boundary

A module holds one service and may hold other programs, each an entry
under `cmd` with the code it runs: an agent the service uploads to a
sandbox, a command-line client. An entry that composes a context or a
runtime module is the service's. Which program runs this package? A
package outside the contexts and `internal/pkg` that the service runs has
none of the service's homes, and moves into one: `explain workflow` lists
them. A package another program runs lives under a name of its own beside
`internal/business`, and uses what it needs, since it has no layers:

```text
cmd/server            the service
cmd/agent             another program
internal/agent        its code: net, os/exec, net/http as it needs
internal/agent/protocol   the wire contract both programs import
```

The two programs share the wire contract alone: a package of types and
constants that imports what domain may. The service reads it from a Port
adapter in infrastructure, a transport handler or a runtime module, and
the other program imports libraries, shared components and clients,
leaving the contexts and the runtime to the service. In the design the
other program is another Bounded Context and the wire contract its
Published Language.

Code whose core is IO, such as the connection handling of a proxy, has no
domain model for the layers to guard. It is written as such a program, or
as an adapter, and a context keeps the decisions: which route, which
tenant, which limit.

## arch/no-generic-package-names

A `common`, `shared`, `utils` or `models` package, or a package beside the
layer packages, collects code without an owning concept. Which concept or
layer owns each piece? Name the package after that concept, or place each
piece in its layer.

## arch/test-code-isolation

Rules leave test support packages (`*test`) and `_test.go` files free,
because a test builds the runtime its subject runs on and states the model
directly; code the service runs on importing one, or `testing` or a test
library, lets an entry reach that code. Is the import there for a test?
Move what needs it into a `_test.go` file or a test support package; a fake
the service really runs on is an adapter in infrastructure. A package the
service runs on whose name ends in `test`, such as `contest`, is renamed:
the ending is what marks test support.

## ddd/transport-thin-adapter

A handler holding a Repository or the Transactor runs business flow beside the
use case. Which use case is the request asking for? Give the flow an
application method or an `application/query` read.

## ddd/handler-single-delegation

A transport method or an event, message or task handler that calls a
second use case on one execution path, or one in a loop, is orchestrating;
a router that picks one use case per branch delegates once. A use case is
an exported Application or Query method taking `ctx` first; a command's
`Validate`, an error's `Code` and a result's accessors are reads. The
handler's own methods and the package's functions count as part of it, and
a func literal handed to other code, such as a route registered on a mux,
is a handler of its own; outside transport a handler is one method, the one
a registration interface declares or a typed `Bind` takes, and the other
methods of its type are use cases. What single operation does
the request stand for? Name it as one Application method that also returns
what the response needs; calls on what that method returned, such as a
cursor's `Next(ctx)`, belong to it. The diagnostic is at the statement
that calls again: the use case call, or the call to the helper that makes
it, so handlers that share a helper are each reported at their own call.

A handler that calls a use case once for each item of a batch moves the
batch into one Application method. That method ranges over what a query
lists when the context's state lists the items until each is handled, and
otherwise enqueues a task for each item or dispatches a Domain Event for
each, whose handler calls the use case for one item (see
`tx/no-within-in-loop`).

```go
// reported: the handler decides the order of two use cases.
if err := h.app.PayOrder(ctx, cmd); err != nil { ... }
order, err := h.query.GetOrder(ctx, cmd.OrderID)

// one use case that returns what the response needs.
order, err := h.app.PayOrder(ctx, cmd)
```

## ddd/port-no-lifecycle-methods

`Start`, `Close` or `Shutdown` on a port leaks an adapter's runtime into a
business capability. Who owns the connection behind the port? The runtime:
register it in `internal/pkg/runtime` with `runtime.Contribute`, as the generated
runtime modules do, or with an fx hook. A handle
a port method returns, such as a subscription, may have `Close`.

## ddd/no-wrapper-for-adopted-contracts

A local interface restating `Within`, `Dispatch`, `DispatchAll`, `Publish`
or `Enqueue`, alone or beside its own methods, duplicates an adopted port.
Does the use case need more than that method? Use the components interface
directly when it needs exactly that; fakes and `tx/*` rules recognise its
symbol:

```go
type Application struct {
	transactor transaction.Transactor // in place of a local interface with Within
	dispatcher event.Dispatcher
}
```
 The `tx/*` and `outbox/*` rules follow an interface restating
`Within`, `Dispatch` or `DispatchAll` by name and signature, and lose the
transaction or the dispatch behind any other name or parameter list.

## wiring/context-module-shape

A context root package without one `fx.Module("business.<ctx>", ...)` has
lost the single place that composes the context; a `Module` that no entry
under `cmd` composes leaves the context out of the process. Which module
should own these providers, and which entry runs them? Declare one module
in the root package as `var Module`, compose every layer's constructors
there, and list it in the entry's fx options, as `jimu add context` generates both.

## wiring/handlers-bound-in-module

A handler type the module provides and leaves out of every registration
(`Register*Handler`, `Bind`, `Subscribe`) receives nothing at runtime. A
type is a handler by the registration interface it implements or, declared
in `application` or `transport`, by a method a typed `Bind` takes, such as
`Handle(ctx, message.Message, *Payload) error`. Which entry point should
reach it? Register it with that function in an `fx.Invoke` of the context
root package, as the generated handlers are bound. The check follows the
functions the root package hands to `fx.Invoke` or to a helper of the
service, the package's own functions they call, and a registration function
of another package handed over by name, such as `fx.Invoke(tasks.Bind)`.
An outbound Port that takes an event, such as
`NotifyCreated(ctx, domain.OrderCreated) error`, is called by the
application, so it needs no registration.

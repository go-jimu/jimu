# Contracts and context boundaries

A context keeps its model private and meets others through published
contracts. A local contract lives in `proto/<ctx>/<audience>/v<N>` with proto
package `<ctx>.<audience>.v<N>`: `private` and `public` RPC served by the
owner's transport, `integration` messages published from the owner's
infrastructure, `task` payloads the owner enqueues and handles.
Translation happens at these edges, so contracts and models evolve
separately.

## Ports

A context calls another context or system, its authority, through a Port
named after that authority, whose methods are the capabilities this
context needs from it, with its own types in and out: a Domain-owned Port in
`domain` when a domain decision needs the answer (`Billing.Authorize`), an
Application Port with the `Port` suffix in `application` when only a use
case does (`BillingPort`). A further need from the same authority becomes
another method on that Port. The Port's adapter lives in
`infrastructure`; it calls the authority's contract or client and
translates that side's model and errors into ours, so the authority's
types stay behind the Port. Facts the other side announces arrive as
integration messages in transport.

```go
type billing struct{ client billingv1connect.BillingServiceClient }

var _ domain.Billing = (*billing)(nil)

func (a *billing) Authorize(ctx context.Context, orderID string, amount domain.Money) error {
	_, err := a.client.Charge(ctx, &billingv1.ChargeRequest{OrderId: orderID, Amount: amount.Cents()})
	if connect.CodeOf(err) == connect.CodeFailedPrecondition {
		return oops.Wrap(domain.ErrPaymentDeclined)
	}
	return oops.Wrap(err)
}
```

The adapter's client is provided where the calling context is composed.
With both contexts in one process it takes the in-process transport, which
reaches the owner's registered handler, interceptors included, without the
listener; `server` is `connectrpc.Server` of `internal/pkg/runtime`:

```go
fx.Provide(func(server connectrpc.Server) billingv1connect.BillingServiceClient {
	return billingv1connect.NewBillingServiceClient(
		connect.NewClient(connectinprocess.New(server.Registry())))
})
```

When the owner becomes its own service, this function takes a `connecthttp`
transport to its address, and the Port and its adapter stay as they are.

## arch/context-isolation

An import of another context's package borrows its model. Does this context
need an answer from the other, or a reaction to something that happened
there? An answer is a Port with its adapter in infrastructure (see `ports`),
a reaction is an integration message, and a shared value type is modelled in
each context.
A task contract stays with its owner. A fact several contexts change
together, such as a set of providers, is published in its owner's contract
and mapped by each caller's adapter, which rejects an unknown value; another
context's ID crosses as an opaque value each context wraps in its own type.

```go
// infrastructure adapter of the calling context
func providerOf(p catalogv1.Provider) (domain.Provider, error) {
	switch p {
	case catalogv1.Provider_PROVIDER_ALPHA:
		return domain.ProviderAlpha, nil
	case catalogv1.Provider_PROVIDER_BETA:
		return domain.ProviderBeta, nil
	}
	return 0, oops.With("provider", p.String()).Wrap(domain.ErrUnknownProvider)
}
```

## arch/contract-visibility

A contract imported away from its audience's edge spreads the wire format
into the model. Which edge does this code sit on? `private`/`public`: the
owner's transport and root package, others' infrastructure; `integration`:
the owner's infrastructure, others' transport and infrastructure; `task`:
the owner's application and transport; external contracts: transport,
infrastructure and the root package.

## ddd/one-port-per-authority

Several Ports of one layer whose adapters depend on the same contract or
client module split one authority by use case. Which authority do
these Ports reach? Merge them into one Port named after it, with a method
per capability, implemented by one adapter; a Domain-owned Port and an
Application Port may still reach the same authority.

## ddd/rpc-through-client

A generated `...Handler` interface held outside the transport that
implements it and the root package that registers it is a contract called
as a Go value. Does the caller need the contract, or the code behind it? The
contract: a Port adapter in infrastructure depends on the generated
`...Client`, in one process too (the code is in `go tool jimu explain
ports`).

```go
type Handler struct{ users userv1connect.UserServiceHandler } // reported
type users struct{ client userv1connect.UserServiceClient }   // the adapter
```

## proto/layout-and-no-internal

Lint and `add` read a contract's owner and audience from its path and
package, so a contract elsewhere, or hand-written code under the generated
root `buf.gen.yaml` names, hides who reads it. Which context publishes it,
and to whom? Place it by that answer; an `internal` audience is `private`.

## proto/public-no-secret-fields

A `password`, `secret` or `token` field in a public message reaches callers
outside the service. What does that audience need to see? Publish a derived
value such as a masked hint, and keep the secret in a private contract; a
`*Response` that issues a credential to its own caller carries it.

## contract/breaking

`buf breaking` against the merge-base found an incompatible change to a
public, integration or task contract that consumers and queued tasks still
use. Is this an extension or a new meaning? Extend compatibly
(`expand-contract`), or publish the next `v<N>` beside the old one. CI needs
`fetch-depth: 0`: without a merge-base, `CI=true` exits 2.

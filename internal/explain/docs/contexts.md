# Contracts and context boundaries

A context keeps its model private and meets others through published
contracts. A local contract lives in `proto/<ctx>/<audience>/v<N>` with proto
package `<ctx>.<audience>.v<N>`: `private` and `public` RPC served by the
owner's transport, `integration` messages published from the owner's
`infrastructure/publication`, `task` payloads the owner enqueues and handles.
Translation happens at these edges, so contracts and models evolve
separately.

## Port and ACL

A context calls another context or system through a port named after the
caller's need (`Payments.Authorize`), with domain types in and out. One ACL
per other side, `infrastructure/<other>_acl.go`, calls that side's private or
public contract and translates its model and errors into ours. Facts the
other side announces arrive as integration messages in
`transport/messagehandler`.

```go
type billingACL struct{ client billingv1connect.BillingServiceClient }

var _ domain.Payments = (*billingACL)(nil)

func (a *billingACL) Authorize(ctx context.Context, orderID string, amount domain.Money) error {
	_, err := a.client.Charge(ctx, &billingv1.ChargeRequest{OrderId: orderID, Amount: amount.Cents()})
	if connect.CodeOf(err) == connect.CodeFailedPrecondition {
		return oops.Wrap(domain.ErrPaymentDeclined)
	}
	return oops.Wrap(err)
}
```

## arch/context-isolation

An import of another context's package borrows its model. Does this context
need an answer from the other, or a reaction to something that happened
there? An answer is a port with an ACL, a reaction is an integration message,
and a shared value type is modelled in each context. A task contract stays
with its owner.

## arch/contract-visibility

A contract imported away from its audience's edge spreads the wire format into
the model. Which edge does this code sit on? `private`/`public`: owner's
`transport/connectrpc` and `<ctx>.go`, others' `<other>_acl.go`;
`integration`: owner's `publication`, others' `messagehandler`; `task`:
owner's `application/task` and `taskhandler`; external contracts: transport,
infrastructure and `<ctx>.go`.

## proto/layout-and-no-internal

Lint and `add` read a contract's owner and audience from its path and package,
so a contract elsewhere, or hand-written code in `gen/`, hides who reads it.
Which context publishes it, and to whom? Place it by that answer; an
`internal` audience is `private`.

## proto/public-no-secret-fields

A `password`, `secret` or `token` field in a public message reaches callers
outside the service. What does that audience need to see? Publish a derived
value such as a masked hint, and keep the secret in a private contract.

## contract/breaking

`buf breaking` against the merge-base found an incompatible change to a
public, integration or task contract that consumers and queued tasks still
use. Is this an extension or a new meaning? Extend compatibly
(`expand-contract`), or publish the next `v<N>` beside the old one; CI needs
`fetch-depth: 0`.

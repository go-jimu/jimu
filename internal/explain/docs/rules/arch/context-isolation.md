# Contexts meet through published contracts

Each bounded context under `internal/business/<ctx>` imports only its own
packages. Another context is reached through what it publishes: its private
or public RPC contract, called from an ACL, and its integration messages,
handled in `transport/messagehandler`. A task contract stays with the context
that enqueues and handles it. This keeps each context free to change its
model without breaking the others, and lets a context move to its own service
later.

## Example

Order asks Billing for a charge through Billing's private contract, from an
ACL in Order's infrastructure that implements a port Order declares:

```go
// internal/business/order/domain/billing.go
package domain

type Billing interface {
	Charge(ctx context.Context, orderID string, amount int64) error
}

// internal/business/order/infrastructure/billing_acl.go
package infrastructure

import (
	billingv1 "example.com/svc/gen/billing/private/v1"
	"example.com/svc/gen/billing/private/v1/billingv1connect"
)

type billingACL struct{ client billingv1connect.BillingServiceClient }

var _ domain.Billing = (*billingACL)(nil)

func (a *billingACL) Charge(ctx context.Context, orderID string, amount int64) error {
	_, err := a.client.Charge(ctx, &billingv1.ChargeRequest{OrderId: orderID, Amount: amount})
	return err
}
```

A fact Order announces reaches Billing as an integration message, which
Billing handles in `internal/business/billing/transport/messagehandler`.

## Moving existing code

1. Find what the importing context uses from the other one: a call, a type,
   or a reaction to something that happened.
2. A call becomes a port in the importing context's domain or application,
   implemented by an `<other>_acl.go` file in its infrastructure that calls
   the other context's private or public contract.
3. A reaction becomes an integration message: the owner publishes it from
   `infrastructure/publication`, the consumer handles it in
   `transport/messagehandler`.
4. A shared value type is copied into each context's domain; each context
   owns its own model of it.
5. Work that belongs to another context's task is requested through that
   context's contract or a message; the owner enqueues its own task.

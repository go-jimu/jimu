# Ports and anti-corruption layers

A context calls anything outside itself through a port it declares in its own
language, and an adapter in infrastructure implements the port. When the
other side is another bounded context or an external system, that adapter is
an anti-corruption layer (ACL) in an `<other>_acl.go` file: it calls the
other side's contract and translates its model into ours. The domain then
keeps its own vocabulary, and a change on the other side is absorbed in one
file.

## Deciding

- The port belongs to the caller: name it after what the caller needs
  (`Payments.Authorize`), with domain types in and out.
- Declare it in domain when a business rule needs the answer, in
  application when only orchestration does.
- One ACL per other side; it translates errors too, so callers see domain
  errors such as `domain.ErrPaymentDeclined`.
- A go-jimu component contract (`transaction.Transactor`,
  `message.Publisher`, `task.Enqueuer`) is already a port: depend on it
  directly, without restating it as a local interface.

## Shape in go-jimu

```go
// internal/business/order/domain/payments.go
type Payments interface {
	Authorize(ctx context.Context, orderID string, amount Money) error
}

// internal/business/order/infrastructure/billing_acl.go
type billingACL struct{ client billingv1connect.BillingServiceClient }

var _ domain.Payments = (*billingACL)(nil)

func NewBillingACL(client billingv1connect.BillingServiceClient) domain.Payments {
	return &billingACL{client: client}
}

func (a *billingACL) Authorize(ctx context.Context, orderID string, amount domain.Money) error {
	_, err := a.client.Charge(ctx, &billingv1.ChargeRequest{OrderId: orderID, Amount: amount.Cents()})
	if connect.CodeOf(err) == connect.CodeFailedPrecondition {
		return oops.With("order_id", orderID).Wrap(domain.ErrPaymentDeclined)
	}
	return oops.With("order_id", orderID).Wrap(err)
}
```

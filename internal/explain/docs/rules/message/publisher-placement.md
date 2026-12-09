# Integration events leave a context through its publication package

A context publishes integration events from `infrastructure/publication`:
`publish.Bind` registers an outbox handler that translates a Domain Event
into an integration message after the transaction commits. Calls to other
services live in `infrastructure/*_acl.go`. These two places are where
`message.Publisher` appears, so every message a context sends is
translated, retried and visible in one place.

## Example

```go
package publication

const OrderPlacedHandler = "order.publish-order-placed"

func Bind(relay *outbox.Outbox, publisher message.Publisher) error {
	return publish.Bind(relay, OrderPlacedHandler, publisher, OrderPlaced)
}

func OrderPlaced(_ context.Context, e domain.OrderPlaced) (publish.Outgoing, error) {
	return publish.Outgoing{
		OccurredAt: e.OccurredAt,
		Payload:    &orderv1.OrderPlaced{OrderId: e.OrderID},
	}, nil
}
```

## Moving existing code

- Replace a direct `Publish` in a use case or repository with a Domain
  Event recorded on the aggregate and dispatched inside the transaction;
  bind its translation in `publication` with `publish.Bind`.
- Move a command sent to another service into an ACL file
  (`infrastructure/<service>_acl.go`) behind a port the application owns.

# One transaction saves one aggregate

Each `Within`/`DoWithin` callback saves one aggregate with one Repository
`Save`, then dispatches that aggregate's events. An aggregate is the unit of
consistency; other aggregates react to its Domain Events in their own
transactions, through must-run Event Handlers the Outbox runs after the
commit. Saves reached through private helpers called from the callback
count as well.

## Example

```go
// application: the use case saves the Order alone.
return a.transactor.Within(ctx, func(ctx context.Context) error {
	if err := a.orders.Save(ctx, order); err != nil {
		return err
	}
	return a.dispatcher.DispatchAll(ctx, order.Events.Drain())
})

// application/eventhandler: the Invoice follows the OrderPaid event.
func (h *Invoicing) Handle(ctx context.Context, paid domain.OrderPaid) error {
	invoice := domain.NewInvoice(paid.OrderID)
	return h.transactor.Within(ctx, func(ctx context.Context) error {
		if err := h.invoices.Save(ctx, invoice); err != nil {
			return err
		}
		return outbox.MarkDone(ctx)
	})
}
```

## Moving existing code

- The second aggregate reacts to something the first one did: raise a
  Domain Event from the first aggregate, bind a must-run Event Handler with
  `outbox.Bind` in `<ctx>.go`, and save the second aggregate there.
- Both objects always change together: they may be one aggregate; see
  `go tool jimu explain aggregate-boundaries`.

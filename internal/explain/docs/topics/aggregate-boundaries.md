# Aggregate boundaries

An aggregate holds exactly the state that one invariant needs to check
atomically, and one transaction saves one aggregate. Everything else between
aggregates is eventually consistent, carried by domain events. Small
aggregates keep transactions short, conflicts rare and each invariant in one
place.

## Deciding

1. Write the invariant as a sentence: "an order's total equals the sum of its
   lines", "a user's email is unique".
2. The data that sentence reads and writes together, in the same instant, is
   one aggregate. Data it only refers to is referenced by ID.
3. A rule spanning aggregates ("a customer has at most three open orders")
   is either moved into one aggregate that owns the count, or checked at
   write time against a read model and repaired by a compensating step when
   a race slips through. Pick by the cost of a rare violation.
4. A use case that changes two aggregates saves one, raises a domain event,
   and an event handler changes the other in its own transaction.

## Shape in go-jimu

```go
func (a *Application) Place(ctx context.Context, cmd PlaceCommand) error {
	order, err := domain.NewOrder(cmd.CustomerID, cmd.Lines)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		if err := a.orders.Save(ctx, order); err != nil {
			return err
		}
		return a.dispatcher.DispatchAll(ctx, order.Events.Drain())
	})
}
```

The use case builds or loads the aggregate and runs the command first; the
`Within` callback holds only `Save` followed by `DispatchAll`, so the
transaction stays as short as the write itself.

The `OrderPlaced` event then reserves stock in the inventory aggregate
through an outbox handler, which retries until it succeeds.

## Signals to revisit

- Frequent `transaction.ErrConflict` on one row: the aggregate is too large
  or too hot; split it or move counters into their own aggregate.
- A use case that loads several aggregates to decide: the invariant may
  belong to one of them, or to a new aggregate.

# Optimistic or pessimistic locking

Aggregates use optimistic locking by default: every aggregate table has a
`version` column, `Save` updates `WHERE id = ? AND version = ?` and increments
it, and a lost race surfaces as a conflict the use case retries. Reads stay
lock-free and contention costs only the rare retry. Pessimistic locking
(`SELECT ... FOR UPDATE`) is reserved for a hot row many writers change at
once, where retries would cost more than waiting.

## Deciding

- Few concurrent writers per aggregate, short use cases: optimistic.
- Many writers on one row (a counter, a stock level), or a use case with a
  side effect that cannot be repeated cheaply: pessimistic. This is the one
  case where the load joins the transaction, because a row lock lives only
  as long as its transaction: the `Within` callback reads with
  `FOR UPDATE`, applies the command, then runs `Save` and `DispatchAll`.
  Every other use case loads and decides before `Within`.
- A conflict on optimistic save is retried by running the whole use case
  again: reload, re-decide, save. Retry `transaction.ErrConflict` only; an
  `ErrOutcomeUnknown` is recovered through the request's idempotency key.

## Shape in go-jimu

```go
func (r *orderRepository) Save(ctx context.Context, order *domain.Order) error {
	data := toDO(order)
	if order.Version == 0 {
		data.Version = 1
		_, err := r.db.Session(ctx).Insert(&data)
		return oops.With("order_id", order.ID).Wrap(err)
	}
	affected, err := r.db.Session(ctx).
		Incr("version").
		Where("id = ? AND version = ?", order.ID, order.Version).
		Update(&data)
	if err != nil {
		return oops.With("order_id", order.ID).Wrap(err)
	}
	if affected == 0 {
		return oops.With("order_id", order.ID).Wrap(domain.ErrStale)
	}
	return nil
}
```

The application maps `domain.ErrStale` to a retry of the use case, or to an
`aborted` answer that the client retries.

# A use case opens one transaction

A use case loads its aggregate, runs the domain command and makes any
external call first, then opens one `Within` (or `idempotency.DoWithin`)
whose callback holds the `Save` and `DispatchAll` that commit together.
One transaction per use case keeps the commit point obvious: the aggregate
and its events commit at once, and a retry repeats the whole use case. The
check follows the callback into the package's private helpers and
closures, so a `Within` reached through a helper counts too. Work that must
commit on its own runs under `transaction.Detach(ctx)`, which starts an
independent transaction on purpose.

## Example

```go
func (a *Application) ChangePassword(ctx context.Context, cmd ChangePassword) error {
	user, err := a.repository.Get(ctx, cmd.UserID)
	if err != nil {
		return err
	}
	if err = user.ChangePassword(cmd.CurrentPassword, cmd.NewPassword); err != nil {
		return err
	}
	return a.transactor.Within(ctx, func(ctx context.Context) error {
		if err := a.repository.Save(ctx, user); err != nil {
			return err
		}
		return a.dispatcher.DispatchAll(ctx, user.Events.Drain())
	})
}
```

## Moving existing code

- A helper called inside the callback opens its own `Within`: let the
  helper take the callback's ctx and do its writes directly; the outer
  transaction already covers them.
- Two `Within` calls in a row: merge their writes into one callback when
  they belong to one aggregate; otherwise keep the first and let a
  must-run Event Handler, reacting to the first aggregate's event, change
  the second aggregate in its own transaction.
- Work that has to commit even when the use case rolls back (an audit
  record, say): run it with `transaction.Detach(ctx)` and say why in a
  comment.

# Events commit with their aggregate

With the Outbox, a use case calls `Save` and then `DispatchAll` inside the
same `Within`/`DoWithin` callback. The Outbox records the events in the
same transaction as the aggregate, so they exist exactly when the change
they describe has committed, and every must-run Event Handler sees each
committed event once.

## Example

```go
return a.transactor.Within(ctx, func(ctx context.Context) error {
	if err := a.repository.Save(ctx, user); err != nil {
		return err
	}
	return a.dispatcher.DispatchAll(ctx, user.Events.Drain())
})
```

## Moving existing code

- `DispatchAll` after `Within` returns: move it into the callback, after
  `Save`, and return its error from the callback.
- `Save` before `Within`, with only `DispatchAll` inside: move `Save` into
  the callback ahead of `DispatchAll`.
- Two separate callbacks: merge them into one; see
  `tx/no-nested-within`.

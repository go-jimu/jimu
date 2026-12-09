# Transaction callbacks pass their own ctx on

Inside a `Within`/`DoWithin` callback, repositories, dispatchers,
`inbox.JoinTx` and `outbox.MarkDone` receive the ctx the callback was given,
or a ctx derived from it. That ctx carries the transaction, so every write
joins it and commits or rolls back with the rest. Naming the callback's
parameter `ctx` lets it shadow the outer one, which keeps the right value in
reach.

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

- The callback ignores its parameter (`func(context.Context) error` or
  `func(_ context.Context) error`): name it `ctx` and pass it on.
- `context.Background()` or `context.TODO()` inside the callback: pass the
  callback's ctx; it carries the deadline and the transaction.
- A helper stores a ctx in a struct field: pass the ctx as the helper's
  first parameter instead.

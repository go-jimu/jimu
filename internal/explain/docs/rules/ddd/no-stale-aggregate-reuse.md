# Aggregates are saved after their last change

A use case changes an aggregate, then saves it once as its last step.
After `repo.Save(ctx, agg)` the function only reads the aggregate, assembles
a result from it or drains its events. The saved version is then the
version the use case returns, and the optimistic lock version matches the
row.

## Example

```go
if err = user.ChangePassword(cmd.CurrentPassword, cmd.NewPassword); err != nil {
	return err
}
return a.transactor.Within(ctx, func(ctx context.Context) error {
	if err := a.repository.Save(ctx, user); err != nil {
		return err
	}
	return a.dispatcher.DispatchAll(ctx, user.Events.Drain())
})
```

## Moving existing code

- A change after `Save`: move it before `Save`.
- A second `Save` of the same aggregate: make all changes first and save
  once.
- A follow-up change that belongs to another use case: let an Event
  Handler reload the aggregate and change it in its own transaction.

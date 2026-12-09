# Idempotent results keep a stable JSON shape

`idempotency.Do[Res]` and `DoWithin[Res]` store the result as JSON and
return the stored copy to a retry. Every exported field of `Res`, and of the
structs it contains, carries an explicit `json` tag, so a retry that
arrives after a deploy renamed a Go field still decodes the result.

## Example

```go
type registrationSnapshot struct {
	UserID string `json:"user_id"`
}

snapshot, replayed, err := idempotency.DoWithin(ctx, a.guard, request,
	func(ctx context.Context) (registrationSnapshot, error) {
		if err := a.repository.Save(ctx, user); err != nil {
			return registrationSnapshot{}, err
		}
		if err := a.dispatcher.DispatchAll(ctx, user.Events.Drain()); err != nil {
			return registrationSnapshot{}, err
		}
		return registrationSnapshot{UserID: user.ID}, nil
	})
```

## Moving existing code

- Tag each field the diagnostic lists with its snake_case name.
- Store as little as a replay needs, such as the ID of what the first call
  created, and load the rest after a replay.

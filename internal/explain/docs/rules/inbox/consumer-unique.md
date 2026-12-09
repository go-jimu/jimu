# Inbox consumer names are constant and unique

`Inbox.Within`, `Inbox.JoinTx` and `Inbox.Middleware` take a constant
consumer name, conventionally `<ctx>.<handler>`, and each name appears once
in the repository. The inbox records each processed message per consumer,
so a unique name lets every consumer deduplicate its own deliveries.
Uniqueness is checked on full runs, which report both sites.

## Example

```go
const welcomeRequestConsumer = "notification.request-welcome"

func (a *Application) RequestWelcomeNotification(ctx context.Context, cmd RequestWelcomeNotification) error {
	notification, err := domain.NewWelcomeNotification(cmd.Recipient, cmd.Reference)
	if err != nil {
		return err
	}
	return a.transactor.Within(ctx, func(ctx context.Context) error {
		_, err := a.inbox.JoinTx(ctx, welcomeRequestConsumer, cmd.Reference, func(ctx context.Context) error {
			if err := a.repository.Save(ctx, notification); err != nil {
				return err
			}
			return a.dispatcher.DispatchAll(ctx, notification.Events.Drain())
		})
		return err
	})
}
```

## Moving existing code

- Replace a computed consumer name with a constant.
- When two consumers share a name, rename one; messages it already
  processed under the old name may be processed once more, so the handler
  must tolerate a repeat.

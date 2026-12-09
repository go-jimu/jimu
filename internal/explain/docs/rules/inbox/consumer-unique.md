# Inbox consumer names are constant and unique

`Inbox.Within`, `Inbox.JoinTx` and `Inbox.Middleware` take a constant
consumer name, conventionally `<ctx>.<handler>`, and each name appears once
in the repository. The inbox records each processed message per consumer,
so a unique name lets every consumer deduplicate its own deliveries.
Uniqueness is checked on full runs, which report both sites.

## Example

```go
const welcomeConsumer = "notification.schedule-welcome"

func (h *Handler) Handle(ctx context.Context, msg message.Message, payload *userv1.UserRegistered) error {
	_, err := h.inbox.JoinTx(ctx, welcomeConsumer, msg.ID(), func(ctx context.Context) error {
		return h.app.ScheduleWelcome(ctx, payload.GetUserId())
	})
	return err
}
```

## Moving existing code

- Replace a computed consumer name with a constant.
- When two consumers share a name, rename one; messages it already
  processed under the old name may be processed once more, so the handler
  must tolerate a repeat.

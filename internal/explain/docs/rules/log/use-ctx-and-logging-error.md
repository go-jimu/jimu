# Logs are structured, carry the context and record errors one way

Services log through `log/slog`. When a `ctx` is in scope the call is the
`*Context` form (`InfoContext(ctx, ...)`) or `LogAttrs`, so the logger's
handler adds the trace and request attributes the context carries. Errors
are logged with `logging.Error(err)`, which records the message and the
oops context in one `error` attribute. Attribute keys are snake_case, the
form dashboards and alerts query.

## Example

```go
func (d *Delivery) Send(ctx context.Context, n *domain.Notification) error {
	if err := d.client.Send(ctx, n.Address); err != nil {
		logging.FromContext(ctx).WarnContext(ctx, "welcome notification failed",
			slog.String("notification_id", n.ID), logging.Error(err))
		return oops.With("notification_id", n.ID).Wrap(err)
	}
	logging.FromContext(ctx).InfoContext(ctx, "welcome notification delivered",
		slog.String("notification_id", n.ID))
	return nil
}
```

## Moving existing code

- `log.Printf(...)` becomes `logging.FromContext(ctx).InfoContext(ctx, msg, attrs...)`
  or a call on the injected `*slog.Logger`; `cmd/client` may keep printing.
- `logger.Info(msg, ...)` inside a function with a `ctx` parameter becomes
  `logger.InfoContext(ctx, msg, ...)`.
- `"error", err` and `slog.Any("error", err)` become `logging.Error(err)`.
- Rename keys such as `orderID` or `retry-count` to `order_id` and
  `retry_count`.

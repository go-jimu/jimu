# Task execution info serves diagnostics

`task.ExecutionInfoFromContext` (task ID, attempt, queue) is read in
`transport/taskhandler` and `internal/pkg/task` to log and trace a run.
Business decisions depend on the task payload alone, so a task behaves the
same on its first attempt and its fifth, and a replayed task does what the
original did.

## Example

```go
func (h *ExpireHandler) Handle(ctx context.Context, t task.Task, payload *taskv1.ExpireOrders) error {
	if info, ok := task.ExecutionInfoFromContext(ctx); ok {
		logging.FromContext(ctx).InfoContext(ctx, "expiring orders",
			slog.String("task_id", info.TaskID), slog.Int("retry_count", info.RetryCount))
	}
	return h.app.ExpireOrders(ctx, application.ExpireOrders{Before: payload.GetBefore().AsTime()})
}
```

## Moving existing code

- Move the call into the task handler and log what it returns.
- When a decision needs data, add it to the task payload (a new field in
  the task proto) and pass it to the use case as part of the command.
- A use case that must behave differently on retries usually needs
  idempotency instead: see `go tool jimu explain idempotency/scope-unique`.

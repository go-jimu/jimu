# Task kinds are unique and versioned; periodic tasks follow their schedule

Each `task.Definition` has a constant kind `<ctx>.<name>.v<N>`, unique in
the repository: queues route and decode tasks by kind, and the version
changes with an incompatible payload. A periodic task is built from a task
without `task.WithID` and gets per-run limits (`WithTimeout`,
`WithMaxRetry`) only, so every run is enqueued with its own ID when the
schedule fires. Uniqueness is checked on full runs, which report both
definitions.

## Example

```go
var SendWelcomeNotification = task.Definition{Kind: "notification.send-welcome.v1"}

func NightlyCleanup(schedule task.Schedule) (task.Periodic, error) {
	t, err := task.New(CleanupNotifications, nil)
	if err != nil {
		return task.Periodic{}, err
	}
	return task.NewPeriodic("notification.nightly-cleanup", schedule, t, task.WithMaxRetry(3))
}
```

## Moving existing code

- Rename a kind to `<ctx>.<name>.v1`; tasks already queued under the old
  kind need a handler registered for it until they drain.
- Express the timing of a periodic task in its schedule, and remove
  `WithProcessAt`, `WithDeadline` and `WithID`.

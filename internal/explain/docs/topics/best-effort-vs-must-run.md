# Best-effort or must-run reactions

Pick the dispatcher by what a lost reaction costs. A reaction that may be
lost on a crash, such as refreshing a cache or a metric, runs best-effort in
memory through `event/inmem`. A reaction the business depends on, such as
counting, publishing an integration message or enqueueing a task, runs
must-run through `event/outbox`: the event is recorded in the use case's
transaction and its handlers run after commit until they succeed.

## Deciding

- Ask what happens if the process dies right after commit. "Nothing anyone
  notices" means best-effort; "a customer or another context misses a fact"
  means must-run.
- Must-run handlers run at least once: make them idempotent, keyed by the
  event's identity or delivery key.
- Must-run handlers retry until they succeed: a failure that will never pass
  wraps `retry.ErrPermanent` and stops, for an operator to look at.
- Integration messages always leave through the outbox, via
  `publish.Bind` in `infrastructure/publication`.

## Shape in go-jimu

```go
// <ctx>.go binds a must-run handler to the outbox under a stable name.
fx.Invoke(func(relay *outbox.Outbox, counts *eventhandler.RegistrationCountHandler) error {
	return outbox.Bind(relay, counts.Name(), counts.Handle)
}),
```

The name is part of the stored record: keep it constant once released, and
unique in the repository.

## Following a handler's success

When a message must follow a handler's own success, the handler dispatches a
new domain event in its transaction and calls `outbox.MarkDone(ctx)` as the
last step; the follow-up then has the same must-run guarantee.

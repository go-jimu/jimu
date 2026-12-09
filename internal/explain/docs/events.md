# Events, messaging and async work

A context records what happened as Domain Events and chooses, per
reaction, what losing it would cost. Reactions the business depends on run
from the outbox after commit, integration messages leave through
`infrastructure/publication`, consumers deduplicate through the inbox, and
deferred work runs as tasks the context owns. Handler names, consumer names
and task kinds are durable keys, so each is a constant, unique in the
repository.

## Best effort vs must run

Ask what happens if the process dies right after commit. A cache refresh or
a metric runs best-effort through `event/inmem`. A count, an integration
message or an enqueued task runs must-run through `event/outbox`: the event
commits with the aggregate and its handlers retry until they succeed, so
they are idempotent, and a failure that will always fail wraps
`retry.ErrPermanent`. When a message must follow
a handler's own success, the handler dispatches a new event in its
transaction and calls `outbox.MarkDone(ctx)` as its last step.

## Polling deadlines

When an outcome is decided elsewhere and arrives only by asking, the
aggregate records the wait as state with a business deadline
(`AwaitingPayment` until `PaymentDueAt`). A task enqueued with
`task.WithProcessAt` polls: its use case asks once before the transaction,
then a domain method (`ObservePayment(status, now)`) settles, expires or
raises `PaymentStillPending`, whose handler schedules the next poll. Expiry
raises an event, so compensation runs must-run; a callback from the other
side, when offered, comes first.

## outbox/event-json-tags

The outbox stores events as JSON and translates them later, possibly after
a deploy renamed a Go field. Every exported field of a Domain Event carries
an explicit snake_case `json` tag (or `json:"-"`), so stored records and
published payloads stay readable across that rename.

## outbox/event-validate-receiver

Events travel as values through `DispatchAll`, the outbox codec and the
handlers. A value-type event declares `Validate() error` on the value
receiver, so every copy satisfies the validation interface and is checked.

## outbox/publish-pure-translation

A translator that reads a clock or other state turns one fact into
different messages. Is the message a function of the fact alone? The
outbox reruns translators on retries and old records, so a `publish.Bind`
translator sets `Payload`, `OccurredAt` and every other field from the
event.

## outbox/handler-name-unique

The outbox keys every pending delivery by handler name, so `outbox.Bind`,
`outbox.NewHandler` and `publish.Bind` take a `const` (or a `Name()` method
returning one), unique in the repository. A released handler keeps its
name until its pending deliveries drain.

## inbox/consumer-unique

The inbox records each processed message per consumer, so `Within`,
`JoinTx` and `Middleware` take a constant consumer name, `<ctx>.<handler>`,
unique in the repository.

## message/publisher-placement

A use case or handler that calls `message.Publisher` sends a message
outside the transaction, untranslated and unretried. Is this a fact the
context announces, or a call to another system? A fact is a Domain Event
that `infrastructure/publication` translates with `publish.Bind` after
commit; a call belongs behind a port, in an ACL
(`infrastructure/<other>_acl.go`).

## task/kind-unique-and-periodic

Queues route and decode tasks by kind, so each `task.Definition.Kind` is a
constant `<ctx>.<name>.v<N>`, unique in the repository, naming the owning
context and the payload version; an incompatible payload gets the next
version. A periodic task comes from a task built without `task.WithID` and
carries per-run limits (`WithTimeout`, `WithMaxRetry`) alone, so every run
the schedule fires is enqueued with its own ID.

## task/no-exec-info-in-domain

A decision that reads the attempt number or task ID behaves differently on
a retry or a replay. Which business fact is the decision waiting for? Put
it in the task payload or the aggregate's state, and read
`task.ExecutionInfoFromContext` for logs and traces in
`transport/taskhandler` and `internal/pkg/task`.

## async/middleware-order

In `task.Chain`, `message.Chain` and `WithMiddleware` the first middleware
is the outermost. `Logging` and `Observing` come before `Recover`, so the
error a recovered panic becomes reaches the log record and the span of the
failed run.

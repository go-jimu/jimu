# Events, messaging and async work

A context records what happened as Domain Events and chooses, per
reaction, what losing it would cost. Reactions the business depends on run
from the outbox after commit, integration messages leave through
a publication in infrastructure, consumers deduplicate through the inbox, and
deferred work runs as tasks the context owns. Handler names, consumer names
and task kinds are durable keys, so each is a constant, unique in the
repository.

## Best effort vs must run

Ask what happens if the process dies right after commit. A cache refresh or
a metric runs best-effort through `event/inmem`. A count, an integration
message or an enqueued task runs must-run through `event/outbox`: the event
commits with the aggregate and its handlers retry until they succeed, so
they are idempotent, and a failure that will always fail wraps
`retry.ErrPermanent`. Both kinds live in `application/eventhandler` and
call one use case; a best-effort handler returns nothing, logs the error
that ends with it, and is bound in the context's `Module` with
`event.Bind` on the `event.Subscriber`. When a message must follow
a handler's own success, the handler dispatches a new event in the
transaction that calls `outbox.MarkDone(ctx)`, the last thing it does.

## Polling deadlines

When an outcome is decided elsewhere and arrives only by asking, the
aggregate records the wait as state with a business deadline
(`AwaitingPayment` until `PaymentDueAt`). A task enqueued with
`task.WithProcessAt` polls: its use case asks once before the transaction,
then a domain method (`ObservePayment(status, now)`) settles, expires or
raises `PaymentStillPending`, whose handler schedules the next poll. Expiry
raises an event, so compensation runs must-run; a callback from the other
side, when offered, comes first.

## outbox/dispatch-recorded-events

Saving or removing an aggregate after calling a domain method that records
Domain Events, while leaving its events undrained, commits the state change
and drops every reaction waiting on it. Does this use case emit business
facts? Drain and dispatch the aggregate's events
(`dispatcher.DispatchAll(ctx, agg.Events.Drain())`) inside the same `Within`
callback right after the write. A function that leaves the dispatch to its
caller drains the events and returns them; returning the aggregate hands
over nothing the caller must act on.

## outbox/publish-pure-translation

A translator that reads a clock or other state turns one fact into
different messages. Is the message a function of the fact alone? The
outbox reruns translators on retries and old records, so a `publish.Bind`
translator sets `Payload`, `OccurredAt` and every other field from the
event.

## message/publisher-placement

A use case or handler that calls `message.Publisher` sends a message
outside the transaction, untranslated and unretried. Is this a fact the
context announces, or a call to another system? A fact is a Domain Event
that an infrastructure publication translates with `publish.Bind` after
commit; a call belongs behind a Port, in its adapter in infrastructure.

## task/no-exec-info-in-domain

A decision that reads the attempt number or task ID behaves differently on
a retry or a replay. Which business fact is the decision waiting for? Put
it in the task payload or the aggregate's state, and read
`task.ExecutionInfoFromContext` for logs and traces in transport and
`internal/pkg/runtime`.

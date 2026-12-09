# Transactions and consistency

A use case commits one aggregate in one transaction. It loads the
aggregate, runs the domain command and makes any external call first; the
`Within` (or `idempotency.DoWithin`) callback then holds `Save` followed by
`DispatchAll`, which with the outbox records the events in the same commit.
The use case `jimu add` generates has this shape and is the reference for
every other one. Repositories reach the database through `*jimuxorm.DB`
and `db.Session(ctx)`, which joins the transaction the callback's `ctx`
carries.

## Optimistic vs pessimistic locking

Aggregates lock optimistically, as the generated repository does: `Save`
updates `WHERE id = ? AND version = ?`, increments `version`, and a lost
race returns the domain's `ErrConcurrentModification`, which transport maps
to `aborted`. A conflict is resolved by running the whole use case again:
reload, decide, save. Choose pessimistic locking (`SELECT ... FOR UPDATE`)
for a hot row with many writers, such as a counter or a stock level, or for
a command whose side effect is costly to repeat. It is the one shape where
the load joins the transaction, because the row lock lasts as long as the
transaction: the `Within` callback loads with `FOR UPDATE`, applies the
command, then runs `Save` and `DispatchAll`.

## tx/no-raw-db-in-business

A repository holding `*xorm.Engine`, `*sql.DB` or `*pgxpool.Pool` has
drifted from the generated repository, which holds `*jimuxorm.DB` and opens
every statement with `db.Session(ctx)` so it joins the caller's
transaction; follow it.

## tx/app-transactor-only

Application holding `*transaction.Manager`, or transport and domain reaching
for transaction machinery, moves the transaction boundary out of the use
case. Which use case owns this unit of work? Open it there through the
`transaction.Transactor` port; transport maps only the `transaction` error
values, such as `ErrConflict`, to protocol codes.

## tx/no-nested-within

A second `Within` in one use case, directly or through a helper, blurs the
commit point. Is the inner work part of this aggregate's change, or a
separate one? Fold it into the one callback, run work that commits on its
own under `transaction.Detach(ctx)`, or split the use case.

## tx/single-aggregate-per-within

Two Repository `Save` calls in one callback mean the transaction spans two
aggregates. Must both change atomically? When they must, the aggregate is
drawn too small (see `aggregate-boundaries`); when eventual consistency is
enough, a must-run Event Handler saves the second aggregate after the first
one's event commits.

## tx/no-background-ctx-in-within

A call inside the callback that gets `context.Background()` or an outer
`ctx` runs outside the transaction, so its write commits apart from the
aggregate; pass the callback's `ctx`, as the generated use case does.

## tx/no-external-io-in-within

A publish, enqueue, RPC or HTTP call inside the callback makes the
transaction wait on a system outside its rollback. Does the command need the
answer, or does the effect need the committed data? An answer the command
needs comes from a port called before `Within`; an effect of the committed
change runs after commit in a must-run Event Handler the outbox drives
(see `best-effort-vs-must-run`).

## outbox/dispatch-inside-tx

`Save` and `DispatchAll` in different transactions let the outbox disagree
with the aggregate; the generated use case runs both in one callback, so
follow it.

## outbox/markdone-tail

A must-run Event Handler that writes calls `outbox.MarkDone(ctx)` as the
last step of its own `Within` callback, so its writes and its outbox record
commit together and a crash before the commit replays both.

## ddd/outcome-unknown-before-cancel

Error mapping that matches `context.Canceled` before
`transaction.ErrOutcomeUnknown` reports a possibly committed write as
cancelled; the generated `transport/connectrpc/error.go` matches the
unknown outcome first, so follow it.

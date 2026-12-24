# Transactions and consistency

A use case commits one aggregate in one transaction and runs its domain
command after every gate. A gate is a check inside the transaction that can
end the use case first: the replay of `idempotency.DoWithin`, the
deduplication of `inbox.JoinTx`, the row lock of `SELECT ... FOR UPDATE`.

- Without a gate, as in the use case `jimu add context` generates, the use case
  loads the aggregate, runs the command and makes any external call first;
  the `Within` callback holds `Save` followed by `DispatchAll`, which with
  the outbox records the events in the same commit. Optimistic locking
  checks `version` at `Save`, so its load stays before `Within`.
- With a gate, the callback loads the aggregate after the gate, runs the
  command, then `Save` and `DispatchAll`, so a retried `CancelOrder`
  replays its first response rather than meeting the order its first run
  cancelled. A command that reads only its input, such as creating a
  User, may run before the gate, keeping costly work like password hashing
  out of the transaction. `go tool jimu add capability idempotency
  --context <ctx>` prints this shape as code.

Repositories reach the database through the transaction adapter's `DB`
(`*jimumysql.DB` or `*jimupgx.DB`) and `db.Session(ctx)`, which joins the
transaction the callback's `ctx` carries. A repository whose aggregate spans several tables saves and loads
it in `db.Manager().WithinOrJoin`, so the rows commit and are read
together with or without a use-case transaction.

## Optimistic vs pessimistic locking

Aggregates lock optimistically, as the generated repository does: `Save`
updates `WHERE id = ? AND version = ?`, increments `version`, and a lost
race returns the domain's `ErrConcurrentModification`, which transport maps
to `aborted`. A conflict is resolved by running the whole use case again:
reload, decide, save. Choose pessimistic locking (`SELECT ... FOR UPDATE`)
for a hot row with many writers, such as a counter or a stock level, or for
a command whose side effect is costly to repeat. The row lock lasts as
long as the transaction, so the `FOR UPDATE` load is a gate and joins the
callback.

## tx/app-transactor-only

Application holding `*transaction.Manager`, or transport reaching for
transaction machinery such as `transaction.Detach`, moves the transaction
boundary out of the use case. Which use case owns this unit of work? Open
it there through the `transaction.Transactor` port; transport maps only the
`transaction` error values, such as `ErrConflict`, to protocol codes. A
transport handler holding the `Transactor` is `ddd/transport-thin-adapter`.

## tx/no-nested-within

A second `Within` in one use case, directly or through a helper, blurs the
commit point. Is the inner work part of this aggregate's change, or a
separate one? Fold it into the one callback, run work that commits on its
own under `transaction.Detach(ctx)`, or split the use case. The diagnostic
is at the statement of the use case that nests or repeats the transaction:
the `Within`, or the call to the helper that opens it, so use cases that
share a helper are each reported at their own call.

```go
// an audit record that commits even when the use case rolls back.
err := a.transactor.Within(transaction.Detach(ctx), func(ctx context.Context) error {
	return a.audit.Append(ctx, entry)
})
```

## tx/no-within-in-loop

A `Within` in a loop of an application function commits once for each turn.
Is the loop a retry, or a batch? An attempt that runs again on a conflict is
the callback of `retry.Do`, which reads the aggregate and opens the
transaction on each attempt and names the errors it retries on:

```go
err := retry.Do(ctx, func(ctx context.Context) error {
	order, err := a.repository.Get(ctx, cmd.ID)
	if err != nil {
		return err
	}
	if err := order.Pay(); err != nil {
		return err
	}
	return a.transactor.Within(ctx, func(ctx context.Context) error {
		if err := a.repository.Save(ctx, order); err != nil {
			return err
		}
		return a.dispatcher.DispatchAll(ctx, order.Events.Drain())
	})
}, retry.WithErrors(transaction.ErrConflict))
```

In a batch each item is a use case of its own, and the batch runs from a
durable record of the items left. Would a run that stops halfway find the
rest again? Where the record is decides the form.

When the context's own state lists the items until each is handled, such as
orders past their deadline, read the list with a query and range over what
it returned. Committing one item takes it out of the list; an item that
fails leaves the others running, and the next run lists it again:

```go
func (a *Application) ExpireDue(ctx context.Context, cmd ExpireDue) error {
	ids, err := a.due.ListDue(ctx, cmd.Now, cmd.Limit)
	if err != nil {
		return err
	}
	var failed []error
	for _, id := range ids {
		if err := a.expire(ctx, id); err != nil {
			failed = append(failed, fmt.Errorf("expire %s: %w", id, err))
		}
	}
	return errors.Join(failed...)
}
```

The rule leaves this loop alone because it ranges over what a call that
takes the ctx returned in the same function. The rest is yours to hold: the
commit takes the item out of what the query lists, an item that fails for
good records that in its state, and expiring one is idempotent, since two
runs can overlap. The use case runs again, on a schedule or from a handler
or task that is retried.

When the items exist only in what started the work, such as the items of
one request or one event, enqueue one task for each; its task handler calls
the use case that commits one. Choose a task too when an item needs its own
backoff or retry limit:

```go
func (a *Application) CloseOrders(ctx context.Context, cmd CloseOrders) error {
	for _, id := range cmd.IDs {
		closing, err := ordertask.NewCloseOrder(id)
		if err != nil {
			return err
		}
		if err := a.enqueuer.Enqueue(ctx, closing); err != nil && !errors.Is(err, task.ErrDuplicate) {
			return err
		}
	}
	return nil
}
```

When the items follow from one aggregate's change, the change dispatches a
Domain Event for each in its transaction and a must-run Event Handler
commits each one.

The loop moves to no other place: in a transport handler or a task handler
it is `ddd/handler-single-delegation`'s, and it is the same loop when each
turn is handed to other code as a function value, such as a worker pool's
`Go`, and when it ranges over an iterator function. The rule reads the loop
a function writes: a helper that holds the loop and runs a function value
it is passed once for each item lies outside it, and the principle holds
there all the same. The diagnostic is at the statement in the loop:
the `Within`, or the call to the helper that opens it, in the function that
holds the loop.

## tx/single-aggregate-per-within

Two Repository writes on one execution path of the callback, one in a
loop, or one that takes a slice of aggregates, such as
`SaveAll(ctx, orders)`, mean the transaction spans several aggregates;
branches that each write a different aggregate commit one per run. A write
that clears what other aggregates hold, such as each Invoice's reference
to a removed Order, changes them too. What would a delay between the two
cost? When it costs only waiting, a must-run Event Handler writes the
second aggregate after the first one's event commits. When the course
between them can stop or be refused half way, as a transfer between two
Wallets can, the course is an aggregate of its own that holds its state.
When one rule binds them at every moment, the aggregate that owns the rule
holds what it reads and writes. `aggregate-boundaries` walks through the
three; a joint change a design makes on purpose is no exception.

A list of like aggregates has no first one whose event the others could
follow. Can one item commit while another fails? Then each is a use case
of its own, run from what a query lists or from a task or a Domain Event
for each, as `tx/no-within-in-loop` shows. When the list holds as a whole
or not at all, as the seats of one Booking do, the Booking is the
aggregate and holds them. A loop moved from the use case into the
Repository is the same transaction.

The check follows the callback, the package functions it calls and the
func literals it calls in place; a func literal handed to another
function, such as a range-over-func iterator's body, lies outside it. The
diagnostic is at the statement that writes again: the write, or the call
to the helper that writes, so transactions that share a helper are each
reported at their own call.

## tx/no-external-io-in-within

The callback holds what commits together: the gate, the load and domain
command after it, Repository writes and `DispatchAll`; the check reads the
callback with the package functions and func literals it calls in place,
and a func literal handed to another function lies outside it. A Port
declared in `domain` or `application`, or `task.Enqueuer.Enqueue`, reaches
a system outside the rollback. Does the command need the answer, or does the effect
need the committed data? An answer the command needs comes from the Port
called before `Within`; an effect of the committed change runs after commit
in a must-run Event Handler the outbox drives (see `best-effort-vs-must-run`).
A Port whose writes belong to this database's transaction is a Repository
and carries the `Repository` suffix on the interface the call is made on,
such as one composed from a `Saver`; a strategy the `domain` package implements, through a generic type too, is
domain code and runs anywhere, as does `internal/pkg` code such as
a clock.

```go
// the command needs the answer: the Port is called before Within.
if err := a.billing.Authorize(ctx, order.ID(), order.Total()); err != nil {
	return err
}
if err := order.Pay(a.clock.Now()); err != nil {
	return err
}
return a.transactor.Within(ctx, func(ctx context.Context) error {
	if err := a.orders.Save(ctx, order); err != nil {
		return err
	}
	return a.dispatcher.DispatchAll(ctx, order.Events.Drain())
})

// the effect needs the committed data: a must-run handler of OrderPaid
// calls the Port after commit, and the outbox retries it.
func (h *NotifyWarehouse) Handle(ctx context.Context, e domain.OrderPaid) error {
	return h.app.ReserveStock(ctx, application.ReserveStock{OrderID: e.OrderID})
}
```

## outbox/dispatch-inside-tx

A Repository write and `DispatchAll` in different transactions let the
outbox disagree with the aggregate; the generated use case runs `Save` and
`DispatchAll` in one callback, so follow it. A callback holding them that
some other call runs, such as a port wrapping the Transactor under its own
method name, is reported at that call: open the transaction with
`transaction.Transactor.Within`.

## tx/outcome-unknown-before-cancel

Error mapping that matches `context.Canceled` before
`transaction.ErrOutcomeUnknown` reports a possibly committed write as
cancelled; the generated `transport/connectrpc/error.go` matches the
unknown outcome first, so follow it. The rule reads a function that matches
both, through `errors.Is`, `==` or a switch case; a stream loop that ends
on `context.Canceled` maps no commit and stays as it is.

# Polling with a deadline

When an outcome is decided elsewhere (a payment provider, a shipment, a
human approval) and arrives only by asking, the aggregate records the wait
as state with a deadline, a task polls on a schedule, and reaching the
deadline is a business transition in its own right. The wait then survives
restarts, every poll is idempotent, and the timed-out case has an owner.

## Deciding

- Store the deadline on the aggregate (`AwaitingPayment` until
  `PaymentDueAt`), set when the wait starts, from a business rule rather than
  a retry budget.
- Each poll is a task enqueued with `task.WithProcessAt` for the next check;
  the handler reloads the aggregate, asks once, and either applies the
  outcome, schedules the next poll, or applies the timeout transition.
- Prefer a callback or message when the other side offers one; keep the poll
  as the fallback that guarantees progress.
- The timeout transition is a domain method (`order.ExpirePayment(now)`)
  that raises an event, so compensation runs must-run through the outbox.
- A periodic task sweeping overdue records catches waits whose poll task was
  lost.

## Shape in go-jimu

```go
func (h *PaymentPoll) Handle(ctx context.Context, p *ordertaskv1.PollPayment) error {
	return h.app.PollPayment(ctx, p.GetOrderId())
}

func (a *Application) PollPayment(ctx context.Context, orderID string) error {
	return a.tx.Within(ctx, func(ctx context.Context) error {
		order, err := a.orders.Get(ctx, orderID)
		if err != nil {
			return err
		}
		status, err := a.payments.Status(ctx, orderID)
		if err != nil {
			return err
		}
		order.ObservePayment(status, a.clock.Now())
		if err := a.orders.Save(ctx, order); err != nil {
			return err
		}
		return a.dispatcher.DispatchAll(ctx, order.Events.Drain())
	})
}
```

`ObservePayment` settles, expires or raises `PaymentStillPending`, whose
handler schedules the next poll.

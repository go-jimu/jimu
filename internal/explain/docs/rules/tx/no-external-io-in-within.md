# Transaction callbacks hold database writes

A `Within`/`DoWithin` callback holds the database writes that commit
together, `Save` and then `DispatchAll`. Calls to brokers, task queues and
other services (`message.Publisher.Publish`, `task.Enqueuer.Enqueue`,
generated RPC clients, `http.Client`) run before the transaction, or after
it commits through a must-run Event Handler that the Outbox drives. The
transaction then stays short, holds its connection only for the writes, and
an external effect happens exactly when the data that justifies it is
committed. The check follows the callback into private helpers and
closures, so a call moved into a helper is still found.

## Example

```go
func (a *Application) Pay(ctx context.Context, cmd Pay) error {
	order, err := a.orders.Get(ctx, cmd.OrderID)
	if err != nil {
		return err
	}
	if err := a.billing.Charge(ctx, order.ID, order.Amount); err != nil {
		return err
	}
	if err := order.MarkPaid(); err != nil {
		return err
	}
	return a.transactor.Within(ctx, func(ctx context.Context) error {
		if err := a.orders.Save(ctx, order); err != nil {
			return err
		}
		return a.dispatcher.DispatchAll(ctx, order.Events.Drain())
	})
}
```

## Moving existing code

- Publishing an integration message: raise a Domain Event instead and
  translate it in `infrastructure/publication` with `publish.Bind`; the
  Outbox publishes it after the commit.
- Enqueueing a task: enqueue it from a must-run Event Handler reacting to
  the aggregate's event, as the template's `WelcomeDeliveryScheduler` does.
- Calling another service whose answer the use case needs: call it before
  `Within`, through the ACL port, and pass the result to the domain
  command.

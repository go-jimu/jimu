# Application and transport stay on component contracts

Application and transport depend on the provider-neutral contracts in
`github.com/go-jimu/components`, such as `transaction.Transactor`,
`event.Dispatcher`, `idempotency.Guard`, `task.Enqueuer` and
`message.Bind`. The adapters in `go-jimu/contrib` and the storage, messaging
and task drivers they wrap are wired by `internal/pkg` and used by
infrastructure. Application raises domain events and leaves integration
messages to `infrastructure/publication`, which translates events with
`publish.Bind`. The use cases then run unchanged on any provider and in tests
with the in-memory fakes.

## Example

```go
package application

import (
	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/transaction"
)

type Application struct {
	tx         transaction.Transactor
	dispatcher event.Dispatcher
	orders     domain.Repository
}

func (a *Application) Place(ctx context.Context, cmd PlaceCommand) error {
	return a.tx.Within(ctx, func(ctx context.Context) error {
		order, err := domain.NewOrder(cmd.Amount)
		if err != nil {
			return err
		}
		if err := a.orders.Save(ctx, order); err != nil {
			return err
		}
		return a.dispatcher.DispatchAll(ctx, order.Events.Drain())
	})
}
```

## Moving existing code

- A contrib adapter or driver in application or transport: depend on the
  components interface it implements and receive it from `<ctx>.go`; the
  capability package in `internal/pkg` provides the adapter.
- A raw database handle: move the query into an infrastructure repository
  behind a domain or query port.
- Publishing from application: raise a domain event instead, and bind its
  translation into an integration message with `publish.Bind` in
  `infrastructure/publication`.

# Provider libraries live where they are adapted

Each provider library has one home. Kafka clients (franz-go and the contrib
kafka adapter) live in `internal/pkg/messagebus`; asynq and Redis in
`internal/pkg/task`; xorm, pgx and the MySQL driver in infrastructure and
`internal/pkg/database`; connect servers in `transport/connectrpc` and
`internal/pkg/connectrpc`, and connect clients in infrastructure ACL files
(`<other>_acl.go`); fx in the context module `<ctx>.go`, `internal/pkg` and
`cmd`. Changing a provider then touches one package, and the rest of the
service speaks the components contracts.

## Example

```go
// internal/business/order/order.go: the context module wires with fx.
package order

var Module = fx.Module("business.order",
	fx.Provide(
		infrastructure.NewOrderRepository,
		application.New,
		orderconnectrpc.NewHandler,
	),
	fx.Invoke(func(handler orderv1connect.OrderServiceHandler, server sharedconnectrpc.Server) {
		orderv1connect.RegisterOrderServiceHandler(server.Registry(), handler)
	}),
)

// internal/business/order/application/application.go: a plain constructor.
package application

func New(tx transaction.Transactor, orders domain.Repository) *Application {
	return &Application{tx: tx, orders: orders}
}
```

## Moving existing code

- Kafka or asynq calls outside their capability package: publish through
  `message.Publisher`, enqueue through `task.Enqueuer`, and register handlers
  with `message.Bind` or `task.Bind`; the capability package wires the
  provider.
- Database access outside infrastructure: move it into a repository in the
  context's infrastructure.
- A connect handler outside `transport/connectrpc`: move it there. A connect
  client call belongs in an `<other>_acl.go` file in infrastructure.
- `fx` in a layer package: keep the constructor a plain function and register
  it in `<ctx>.go`.

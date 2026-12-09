# Every context has its module file

Each bounded context `internal/business/<ctx>` has a root package with
`<ctx>.go`, which declares `var Module = fx.Module("business.<ctx>", ...)`:
the one place that provides the context's adapters, use cases and handlers
and binds them. A context with an `application/` package declares its
`Application` type and constructor in `application/application.go`. Agents
and readers then find every context's wiring and write side in the same
files.

## Example

```go
// internal/business/order/order.go
package order

var Module = fx.Module(
	"business.order",
	fx.Provide(
		infrastructure.NewOrderRepository,
		application.NewApplication,
		orderconnectrpc.NewHandler,
	),
	fx.Invoke(func(handler orderv1connect.OrderServiceHandler, server sharedconnectrpc.Server) {
		orderv1connect.RegisterOrderServiceHandler(server.Registry(), handler)
	}),
)
```

## Moving existing code

- The module lives in another file (`module.go`, `wire.go`): rename the
  file to `<ctx>.go`.
- The module is named otherwise: rename it to `business.<ctx>`.
- The Application type lives in another file: move the type and
  `NewApplication` into `application.go` and keep use cases in their own
  files.
- A context without a root package: `go tool jimu add` scaffolds one;
  otherwise create `<ctx>.go` and add its `Module` to the entry's module
  list before `pkg.Lifecycle`.

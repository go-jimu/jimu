# Entry points assemble modules and internal/pkg serves every context

An entry point under `cmd` assembles the service from context modules
(`internal/business/<ctx>`, the root package exposing `fx.Module`) and the
capability modules in `internal/pkg`. `internal/pkg` holds the runtime every
context shares (database, connect server, event bus, outbox, messaging,
tasks) and stays independent of business packages and contracts. Contexts
then plug into the runtime through their own modules, and the runtime stays
reusable as contexts come and go.

## Example

```go
// cmd/server/main.go
package main

func main() {
	fx.New(
		pkg.Module,
		outbox.Module,
		order.Module,
		billing.Module,
		pkg.Lifecycle,
	).Run()
}

// internal/business/order/order.go registers its handler with the runtime.
var Module = fx.Module("business.order",
	fx.Provide(orderconnectrpc.NewHandler),
	fx.Invoke(func(handler orderv1connect.OrderServiceHandler, server sharedconnectrpc.Server) {
		orderv1connect.RegisterOrderServiceHandler(server.Registry(), handler)
	}),
)
```

## Moving existing code

- An entry imports a layer package: export what it needs from the context
  module and add the module to the entry's module list.
- `internal/pkg` imports a context or a contract: move the context-specific
  part into that context and let its module register it with the runtime,
  for example a handler registered through `fx.Invoke`.

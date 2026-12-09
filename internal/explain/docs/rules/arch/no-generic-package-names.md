# Every package names what it owns

A context holds exactly its layer packages: the root module package,
`domain`, `application` with `query`, `task` and `eventhandler`,
`infrastructure` with `publication`, and `transport` with `connectrpc`,
`messagehandler` and `taskhandler`. Anywhere in the service, a package is
named after the capability or concept it owns, so its imports read as
intent and code lands in the layer whose responsibility it carries.
`common`, `shared`, `util`, `utils`, `model`, `models`, `helper`, `helpers`,
`misc` and `base` gather unrelated code and are renamed.

## Example

```text
internal/business/order/
  order.go                    fx.Module("business.order", ...)
  domain/                     Order, Money, events, Repository port
  application/                Application, commands
  application/query/          read use cases and DTOs
  application/eventhandler/   reactions to domain events
  application/task/           task payload builders
  infrastructure/             repositories, convert.go, ACLs
  infrastructure/publication/ integration message translation
  transport/connectrpc/       RPC handlers
  transport/messagehandler/   integration message handlers
  transport/taskhandler/      task handlers
```

```go
// A shared money type lives in the domain that owns its rules.
package domain

type Money struct {
	Amount   int64
	Currency string
}
```

## Moving existing code

1. For each type or function in the package, find the layer whose
   responsibility it carries: business rule or value (domain), use case
   (application), read model (application/query), adapter (infrastructure),
   protocol mapping (transport).
2. Move it there; a type several contexts need is copied into each, since
   each context owns its model.
3. A runtime helper outside contexts moves into `internal/pkg/<capability>`
   named after what it provides.

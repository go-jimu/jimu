# Each contract is used where its audience reaches the service

A contract is a generated package recognised by its `protoc-gen-go` or
`protoc-gen-connect-go` header and the proto package in its descriptor,
whether it lives in local `gen/` or in an IDL module. Its proto package
`<ctx>.<audience>.v<N>` says who uses it:

- `private` and `public`: served by the owning context's
  `transport/connectrpc` and registered by its module `<ctx>.go`; called by
  other contexts from infrastructure ACL files (`<other>_acl.go`).
- `integration`: published from the owner's `infrastructure/publication`;
  consumed by other contexts' `transport/messagehandler`.
- `task`: built in the owner's `application/task`; handled in its
  `transport/taskhandler`.
- Any other proto package (an external contract with its own naming):
  transport and infrastructure, and the module `<ctx>.go` that registers a
  handler serving it (`go tool jimu add <name> --contract` writes both).

Entry points in `cmd` may use any contract. Third-party descriptors
(`google.*`, `grpc.*`, `opentelemetry.*`) are libraries, outside this rule.
Mapping at these edges keeps the wire format out of the model, so a contract
evolves by its compatibility promise and the model by the business.

## Example

```go
// transport/connectrpc/assembler.go maps the private contract.
package connectrpc

import orderv1 "example.com/svc/gen/order/private/v1"

func toCommand(req *orderv1.PlaceRequest) application.PlaceCommand {
	return application.PlaceCommand{Amount: req.GetAmount()}
}

// infrastructure/publication/publication.go translates an event.
package publication

import orderintegrationv1 "example.com/svc/gen/order/integration/v1"

func placed(e domain.OrderPlaced) (*orderintegrationv1.OrderPlaced, error) {
	return &orderintegrationv1.OrderPlaced{OrderId: e.OrderID}, nil
}
```

## Moving existing code

- A private or public contract in application or domain: map it in
  transport, and pass application commands and results inward.
- Another context's private contract outside an ACL: move the call into an
  `<other>_acl.go` file in infrastructure behind a port.
- An integration contract outside publication or a message handler:
  translate domain events in `infrastructure/publication`, and handle
  incoming messages in `transport/messagehandler`.
- A task contract outside `application/task` and `transport/taskhandler`:
  build the payload in `application/task`, enqueue it from there, and decode
  it in the task handler.

# Dependencies inside a context point inward

Inside a context, every import points towards domain. Domain imports only its
own domain packages; application imports domain and the ports it declares;
transport imports application and domain; infrastructure imports domain and
application and implements their ports. Application and transport receive
runtime from `internal/pkg` through the context module rather than importing
it. The business rules then compile and test without databases, brokers or
protocols, and each outer layer can be replaced on its own.

## Example

```go
// application/application.go: depends on a port declared in domain.
package application

type Application struct {
	tx    transaction.Transactor
	users domain.Repository
}

// infrastructure/user_repository.go: implements the domain port.
package infrastructure

var _ domain.Repository = (*userRepository)(nil)

// transport/connectrpc/handler.go: calls the application use case.
package connectrpc

func (h *Handler) Create(ctx context.Context, req *userv1.CreateRequest) (*userv1.CreateResponse, error) {
	user, err := h.app.Register(ctx, toCommand(req))
	if err != nil {
		return nil, toConnectError(err)
	}
	return toResponse(user), nil
}
```

## Moving existing code

- Application uses an infrastructure type: declare the interface it needs in
  application (or domain, for repositories), make the infrastructure type
  implement it with a constructor returning the interface, and provide that
  constructor from `<ctx>.go`.
- Application or transport uses `internal/pkg`: depend on the components
  interface the runtime provides (such as `transaction.Transactor`) and let
  `<ctx>.go` pass it in.
- Transport uses infrastructure: add an application use case or query that
  wraps the behaviour and call that from the handler.
- Infrastructure uses transport: move the shared mapping or type into
  application or domain.
- Domain uses an outer layer: move the type into domain, or declare a domain
  port the outer layer implements.

# Domain holds business rules and value types

Domain imports its own packages, value and algorithm libraries (such as
`github.com/samber/oops`, `github.com/google/uuid`, `golang.org/x/crypto`,
decimal types, `net/url`, `time`) and the components packages `event`,
`fsm` and `validation`. Contracts, `go-jimu/contrib`, `internal/pkg`, the
components runtime packages, `database/sql`, `net/http`, `log`, `log/slog`,
and RPC, ORM, broker, DI and OpenTelemetry SDKs belong to the outer layers.
Domain then states the business in its own terms, and every rule in it is
testable with plain values.

## Example

```go
package domain

import (
	"github.com/go-jimu/components/event"
	"github.com/google/uuid"
	"github.com/samber/oops"
)

type Order struct {
	ID     string
	Status Status
	Events event.Collection
}

type Payments interface {
	Authorize(ctx context.Context, orderID string, amount Money) error
}

func NewOrder(amount Money) (*Order, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return nil, oops.Wrap(err)
	}
	return &Order{ID: id.String(), Status: StatusPending, Events: event.NewCollection()}, nil
}
```

## Moving existing code

- A protocol, database or broker call: declare a port in domain (such as
  `Payments` above) and implement it in infrastructure.
- A contract type: map it to a domain type in transport or infrastructure and
  pass the domain type inward.
- Logging: return an error or raise a domain event; application or
  infrastructure logs it.
- Spans and metrics: record them in transport or infrastructure.
- `fx`: register the domain constructors in the context module `<ctx>.go`.
- A runtime package from components (such as `transaction` or
  `event/outbox`): move the code that needs it into application.

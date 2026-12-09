# The service builds on maintained modules

Each retired module is replaced by its maintained successor, so the service
has one way to do each thing and every component agrees on it:

| Retired | Successor |
|---|---|
| `github.com/pkg/errors` | `github.com/samber/oops` |
| `github.com/golang/protobuf` | `google.golang.org/protobuf` |
| `github.com/bufbuild/connect-go` | `connectrpc.com/connect` |
| `github.com/satori/go.uuid` | `github.com/google/uuid` |

The rule covers test files too.

## Example

```go
import "github.com/samber/oops"

func (r *repository) Get(ctx context.Context, id string) (*domain.Order, error) {
	var do orderDO
	has, err := r.db.Session(ctx).ID(id).Get(&do)
	if err != nil {
		return nil, oops.With("order_id", id).Wrap(err)
	}
	if !has {
		return nil, oops.With("order_id", id).Wrap(domain.ErrNotFound)
	}
	return toDomain(do)
}
```

## Moving existing code

- `errors.Wrap(err, msg)` becomes `oops.Wrapf(err, msg)`; `errors.New`
  becomes `oops.New` or a sentinel from the standard `errors` package;
  `errors.Cause` becomes `errors.Is` or `errors.As`.
- `github.com/golang/protobuf/proto` becomes `google.golang.org/protobuf/proto`;
  regenerate the code with the current `protoc-gen-go`.
- `github.com/bufbuild/connect-go` becomes `connectrpc.com/connect`;
  regenerate with the current `protoc-gen-connect-go`.
- `uuid.NewV4()` from satori becomes `uuid.NewV7()` from `github.com/google/uuid`.
- Run `go mod tidy` afterwards so the retired module leaves `go.mod`.

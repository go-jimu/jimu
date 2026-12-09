# Adapters assert the port they implement

An infrastructure adapter or RPC Handler declares
`var _ Port = (*impl)(nil)` next to its type, and its `New*` constructor
returns the port. The compiler then reports a signature drift at the
adapter, and Fx provides the interface the consumers depend on.

## Example

```go
type userRepository struct {
	db *jimuxorm.DB
}

var _ domain.Repository = (*userRepository)(nil)

func NewUserRepository(db *jimuxorm.DB) domain.Repository {
	return &userRepository{db: db}
}
```

## Moving existing code

- A constructor returning the concrete type: change its result to the
  port interface the consumers use.
- An adapter without the assertion: add `var _ Port = (*impl)(nil)` under
  the type declaration.
- A helper type that implements no port: give it an unexported
  constructor (`newX`), or fold it into the adapter that uses it.

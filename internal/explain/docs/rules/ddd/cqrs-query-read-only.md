# Queries read through their own repository

`application/query` answers questions: it holds a query repository it
declares itself and returns read models. Use cases in `application` own
writes, so the Transactor, the event Dispatcher, the idempotency Guard and
the domain Repositories belong there. A query can then read from a replica
or a projection without touching the write path.

## Example

```go
package query

type Repository interface {
	Get(ctx context.Context, id string) (*User, error)
}

type Users struct {
	repository Repository
}

func NewUsers(repository Repository) *Users {
	return &Users{repository: repository}
}

func (u *Users) Get(ctx context.Context, id string) (*User, error) {
	return u.repository.Get(ctx, id)
}
```

## Moving existing code

- Move a method that saves, dispatches or guards into an `Application`
  use case and call it from transport.
- Replace a domain Repository used for reads with a query `Repository`
  declared in `application/query`, implemented in infrastructure next to
  the write repository.

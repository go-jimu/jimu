# Read models

Reads go through `application/query`: a query use case, its DTOs and a
query repository interface, implemented in infrastructure with plain SQL or
xorm reads shaped for the answer. Writes go through aggregates. Separating
them lets each read return exactly what its caller shows, without loading
aggregates or bending the domain model to a screen.

## Deciding

- A read of one context's own tables: a query repository reads them
  directly and maps rows to DTOs.
- A read that joins several aggregates of the same context: still a query
  repository, one SQL statement.
- A read that needs another context's data, or an expensive aggregate: a
  projection table, owned by the reading context, kept current by a must-run
  event or message handler. Mark it `-- Role: projection` in `schema.sql`.
- A read that must see its own write immediately: read through the
  aggregate's repository in the same use case, or return the written state
  from the write use case.

## Shape in go-jimu

```go
// application/query/users.go
type Repository interface {
	Get(ctx context.Context, id string) (*User, error)
}

type Users struct{ repo Repository }

func (q *Users) Get(ctx context.Context, id string) (*User, error) {
	return q.repo.Get(ctx, id)
}
```

Query use cases take no Transactor, dispatcher or domain repository; the
read path stays read-only.

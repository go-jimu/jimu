# Business code reaches the database through the DB wrapper

Repositories and query repositories in a context hold `*jimuxorm.DB` and open
every statement with `db.Session(ctx)`. The session joins the transaction
that `Within` put in `ctx`, so a write and the outbox record it produces
commit together, and a read inside a use case sees that use case's writes.
`internal/pkg/database` owns the `*xorm.Engine` (or `*sql.DB`,
`*pgxpool.Pool`) and wraps it once.

## Example

```go
type userQueryRepository struct {
	db *jimuxorm.DB
}

func NewUserQueryRepository(db *jimuxorm.DB) query.Repository {
	return &userQueryRepository{db: db}
}

func (r *userQueryRepository) Get(ctx context.Context, id string) (*query.User, error) {
	var do userDO
	has, err := r.db.Session(ctx).ID(id).Get(&do)
	if err != nil {
		return nil, oops.With("user_id", id).Wrap(err)
	}
	if !has {
		return nil, oops.With("user_id", id).Wrap(query.ErrNotFound)
	}
	return toQueryUser(do), nil
}
```

## Moving existing code

- Change the constructor parameter from `*xorm.Engine` to `*jimuxorm.DB`;
  fx already provides it from `internal/pkg/database`.
- Replace `r.engine.Where(...)` and `r.engine.NewSession()` with
  `r.db.Session(ctx).Where(...)`; drop manual `Begin`/`Commit`, which
  `transaction.Transactor.Within` now owns.
- Tests that open their own engine stay as they are: `_test.go` files are
  outside this rule.

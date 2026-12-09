# Mapping files map values only

`convert.go` and `assembler.go` turn one value into another: domain to DO,
DO to domain, domain to result. Repositories, Transactors and anything
taking a `context.Context` stay in the callers, so a mapping runs anywhere,
is tested without I/O, and a repository reads as load, map, return.

## Example

```go
// infrastructure/user_repository.go
func (r *userRepository) Get(ctx context.Context, id string) (*domain.User, error) {
	var data userDO
	if _, err := r.db.Session(ctx).ID(id).Get(&data); err != nil {
		return nil, oops.Wrap(err)
	}
	return userFromDO(&data)
}

// infrastructure/convert.go
func userFromDO(data *userDO) (*domain.User, error) { /* fields only */ }
```

## Moving existing code

- A mapping loads related rows: load them in the repository and pass them
  to the mapping as arguments.
- A mapping keeps a Repository or Transactor field: move the field to the
  repository or use case that calls the mapping.

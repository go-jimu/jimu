# Aggregates come from factories or validated restores

A new aggregate comes from its domain factory (`domain.NewUser(...)`),
which checks the input and records the creation event. A stored aggregate
is restored with a struct literal in `infrastructure/convert.go` (or mapped
in `application/assembler.go`), and the restoring function calls its
`Validate()` before returning it. Every aggregate in memory then satisfies
its invariants.

## Example

```go
// infrastructure/convert.go
func userFromDO(data *userDO) (*domain.User, error) {
	user := &domain.User{
		ID:      data.ID,
		Name:    data.Name,
		Version: data.Version,
		Events:  event.NewCollection(),
	}
	if err := user.Validate(); err != nil {
		return nil, oops.With("user_id", data.ID).Wrap(err)
	}
	return user, nil
}
```

## Moving existing code

- A literal that creates a new aggregate in application or transport:
  call the domain factory instead; add one if it is missing.
- A restore without `Validate()`: call it after building the literal and
  return its error.
- A restore outside `convert.go`: move the mapping function into
  `convert.go`.

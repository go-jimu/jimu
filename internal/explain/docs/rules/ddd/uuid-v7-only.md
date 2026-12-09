# New IDs are UUIDv7

New identifiers come from `uuid.Must(uuid.NewV7())`. Version 7 UUIDs start
with a timestamp, so primary-key inserts land at the end of the index and
IDs sort by creation time. `uuid.Parse` and the other readers of existing
IDs are unaffected.

`go tool jimu lint --fix` rewrites `uuid.New()` to
`uuid.Must(uuid.NewV7())` and `uuid.NewString()` to
`uuid.Must(uuid.NewV7()).String()`.

## Example

```go
func NewUser(name, password, email string) (*User, error) {
	user := &User{
		ID:    uuid.Must(uuid.NewV7()).String(),
		Name:  name,
		Email: email,
	}
	return user, user.Validate()
}
```

## Moving existing code

- Run `go tool jimu lint --fix ./...`; it changes only the calls.
- Existing rows keep their version 4 IDs; both versions parse and compare
  the same way, so a migration is unnecessary.

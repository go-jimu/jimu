# Aggregates change through their methods

Outside domain, code changes an aggregate (a domain struct holding
`event.Events` or `event.Collection`) by calling its methods. The methods
check the invariants and record the Domain Events, so every change is
valid and observable, whichever layer asks for it. Field assignment, index
assignment and `&agg.Field` stay inside the domain package.

## Example

```go
// domain/user.go
func (u *User) ChangePassword(current, next string) error {
	if err := u.checkPassword(current); err != nil {
		return err
	}
	u.PasswordHash = hash(next)
	u.Events.Add(PasswordChanged{UserID: u.ID, OccurredAt: time.Now()})
	return nil
}

// application/password.go
if err = user.ChangePassword(cmd.CurrentPassword, cmd.NewPassword); err != nil {
	return err
}
```

## Moving existing code

- Application sets a field: add a domain method named after the business
  action, move the assignment and its checks there, and call it.
- Infrastructure restores fields one by one: build the aggregate with one
  struct literal in `infrastructure/convert.go` and call `Validate()`; see
  `ddd/no-literal-aggregate-new`.

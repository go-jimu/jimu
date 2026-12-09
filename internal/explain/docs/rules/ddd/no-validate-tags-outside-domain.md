# Business invariants live on domain types

`validate:"..."` tags state business invariants, and they sit on domain
types, checked once by the domain factory or `Validate()`. Commands, DTOs,
data objects and configuration then carry plain fields, and each invariant
has one definition.

## Example

```go
// domain
type User struct {
	Name  string `validate:"required,max=24"`
	Email string `validate:"required,email,max=48"`
}

func NewUser(name, email string) (*User, error) {
	user := &User{ID: uuid.Must(uuid.NewV7()).String(), Name: name, Email: email}
	return user, user.Validate()
}

// application
type CreateUser struct {
	Name  string
	Email string
}
```

## Moving existing code

- Move each constraint onto the matching domain field (merging duplicates)
  and build the domain value in the use case.
- Configuration checks belong in the option's `Validate() error` method.

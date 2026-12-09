# Domain types describe the model

Domain structs carry domain tags such as `validate`. Persistence,
configuration and wire formats live with the code that owns them: xorm and
db tags on infrastructure data objects, yaml and toml on configuration,
protobuf on generated contracts, json on DTOs and contracts. Domain Events
are the exception that carries `json` tags, because the outbox stores them
as JSON.

## Example

```go
// domain
type User struct {
	ID    string `validate:"required,uuid"`
	Email string `validate:"required,email,max=48"`
}

// infrastructure/do.go
type userDO struct {
	ID    string `xorm:"'id' pk"`
	Email string `xorm:"'email'"`
}
```

## Moving existing code

- Create the data object in `infrastructure/do.go` with the tags, and map
  between it and the domain type in `convert.go`.
- Move json tags to the DTO or contract that serialises the value; keep
  them on Domain Events.

# Data objects live in infrastructure and name their table

Structs with xorm tags are data objects: they sit in the owning context's
`infrastructure` (conventionally `do.go`) or in `internal/pkg`, and
implement `TableName() string`. The table name then matches `schema.sql`
whatever the Go type is called, and the domain and application layers keep
their own types.

## Example

```go
type userDO struct {
	ID      string `xorm:"'id' pk"`
	Name    string `xorm:"'name'"`
	Version int    `xorm:"'version'"`
}

func (userDO) TableName() string { return "user" }
```

## Moving existing code

- Move the struct into `infrastructure/do.go` and convert to and from
  domain types in `infrastructure/convert.go`.
- Add `TableName()` returning the table name from `schema.sql`.

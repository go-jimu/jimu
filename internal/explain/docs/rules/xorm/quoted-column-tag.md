# xorm tags name columns

An xorm tag is `-`, a quoted column name (`'created_at'`), or a quoted
column name with `pk` (`'id' pk`). Bare words in an xorm tag switch on
features: a column called `version` turns on optimistic locking, one called
`created` fills itself in. Quoting keeps every column a plain column, and
repositories set versions and timestamps explicitly.

`go tool jimu lint --fix` quotes tags whose only words are a column name
and `pk`.

## Example

```go
type userDO struct {
	ID        string             `xorm:"'id' pk"`
	Name      string             `xorm:"'name'"`
	Version   int                `xorm:"'version'"`
	CreatedAt database.Timestamp `xorm:"'created_at'"`
}

func (userDO) TableName() string { return "user" }
```

## Moving existing code

- Run `go tool jimu lint --fix ./...` for tags such as `xorm:"name"` and
  `xorm:"id pk"`.
- For tags with features (`version`, `created`, `updated`, `deleted`,
  types, `notnull`), quote the column and move the behaviour into the
  repository: increment and compare `version` in the update's `WHERE`, and
  set timestamps in `convert.go`. Column types and constraints live in
  `schema.sql`.

# DOs and store tables match schema.sql

Every DO (a struct with `xorm` tags and a `TableName()` method) maps a table
that `schema.sql` creates, and each of its columns exists there, so a fresh
database built from `schema.sql` serves the code that ships with it. Each
contrib store the service builds (`outboxxorm.Store`, `idempotencyxorm.Store`,
`inboxxorm.Store`) has its table in `schema.sql` with exactly the columns of
the store's `Schema()`.

Columns come from the quoted name in the `xorm` tag (`'col'`), else its first
plain word, else the field name in snake_case; `-` and `extends` fields are
skipped. Types and indexes of store tables are compared against a real MySQL
by each capability's `schema_integration_test.go`.

## Example

```go
type orderDO struct {
	ID         string `xorm:"'id' pk"`
	TotalCents int64  `xorm:"'total_cents'"`
	Version    int    `xorm:"'version'"`
}

func (orderDO) TableName() string { return "order" }
```

```sql
CREATE TABLE `order` (
  `id` varchar(36) NOT NULL COMMENT 'Order UUIDv7',
  `total_cents` bigint NOT NULL COMMENT 'Total in cents',
  `version` int unsigned NOT NULL DEFAULT '1' COMMENT 'Optimistic lock version',
  ...
```

## Moving existing code

- A DO column the table lacks: add the column to `schema.sql` and a patch, or
  remove the field when the code no longer needs it.
- A DO that maps a missing table: create it in `schema.sql` with its owner
  and a patch, or correct `TableName()`.
- A missing or drifted store table: copy the `CREATE TABLE` of the store's
  `Schema()` into `schema.sql` under `-- Owner: <internal/pkg package>`,
  with a patch that brings existing databases there.

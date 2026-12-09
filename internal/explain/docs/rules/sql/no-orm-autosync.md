# Migrations own the schema

The schema is `migrations/<db>/schema.sql` plus its patches, reviewed with
the change and applied by the migration step. Production code reads and
writes tables that already exist, so the database a service runs against
is the one the reviewed DDL describes. xorm `Sync`, `Sync2`,
`SyncWithOptions`, `CreateTables` and `CreateTable` serve tests and test
support packages such as `mysqltest`.

## Example

```sql
-- migrations/mysql/schema.sql
-- Owner: order
CREATE TABLE `order` (
  `id` VARCHAR(36) NOT NULL COMMENT 'order ID',
  `version` BIGINT NOT NULL COMMENT 'optimistic lock version',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='orders';
```

```go
func NewDB(engine *xorm.Engine) (*jimuxorm.DB, error) {
	return jimuxorm.New(engine)
}
```

## Moving existing code

- Write the table into `schema.sql` (and a patch for databases that
  already exist), then delete the sync call.
- Integration tests that need tables load `schema.sql` through
  `mysqltest`, which may keep calling the sync helpers.

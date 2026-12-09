# Aggregate tables carry the standard columns

A table that persists an Aggregate has `id` (the UUIDv7 primary key),
`version` (the optimistic lock), `created_at` and `updated_at`, plus
`deleted_at` when the Aggregate is soft-deleted. Repositories, the
optimistic-locking update and keyset pages rely on them in every context.

A read-model table, filled by an event handler and rebuildable from events,
declares `-- Role: projection` in its comment block and chooses its own
columns. Tables of contrib stores follow the store.

## Example

```sql
-- Owner: order
-- The Order Aggregate.
CREATE TABLE `order` (
  `id` varchar(36) NOT NULL COMMENT 'Order UUIDv7',
  `version` int unsigned NOT NULL DEFAULT '1' COMMENT 'Optimistic lock version',
  `created_at` bigint NOT NULL DEFAULT '0' COMMENT 'Creation time in Unix milliseconds',
  `updated_at` bigint NOT NULL DEFAULT '0' COMMENT 'Update time in Unix milliseconds',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Orders';

-- Owner: order
-- Role: projection
-- Orders per day, projected from OrderPlaced.
CREATE TABLE `order_daily` (...);
```

```go
type orderDO struct {
	ID        string             `xorm:"'id' pk"`
	Version   int                `xorm:"'version'"`
	CreatedAt database.Timestamp `xorm:"'created_at'"`
	UpdatedAt database.Timestamp `xorm:"'updated_at'"`
}
```

## Moving existing code

- Add the missing columns in a patch with defaults, so rows written by the
  running version stay valid, then map them in the DO.
- A table that only an event handler writes is a projection: add
  `-- Role: projection` above its `CREATE TABLE`.

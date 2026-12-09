# Tables, indexes and columns are named and described one way

Business tables use lower snake_case singular names (`order_line`), their
indexes are `idx_<columns>` and unique ones `uniq_<columns>`, and every
table and column carries a `COMMENT` that says what it holds. Names read the
same in SQL, DOs and logs, and the comments are the schema's documentation
for whoever queries it next.

Tables of contrib stores (`outbox_records`, `idempotency_records`,
`inbox_records`, or a table with exactly a store's columns) follow the store
instead and are checked by `schema/do-ddl-and-capability-sync`. A last word
ending in `s` reads as plural unless it ends in `ss`, `us` or `is`.

## Example

```sql
-- Owner: order
CREATE TABLE `order_line` (
  `id` varchar(36) NOT NULL COMMENT 'Line UUIDv7',
  `order_id` varchar(36) NOT NULL COMMENT 'Order the line belongs to',
  `sku` varchar(32) NOT NULL COMMENT 'Stock keeping unit',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uniq_order_id_sku` (`order_id`, `sku`),
  KEY `idx_sku` (`sku`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Lines of an order';
```

```go
func (orderLineDO) TableName() string { return "order_line" }
```

## Moving existing code

- Renaming a table or index is a schema change: edit `schema.sql`, append the
  `RENAME TABLE` or `ALTER TABLE ... RENAME INDEX` to a patch with its
  headers, and update `TableName()` in the same change.
- Adding a comment is `ALTER TABLE ... MODIFY COLUMN` with the full column
  definition, or `ALTER TABLE ... COMMENT='...'`, in a patch.

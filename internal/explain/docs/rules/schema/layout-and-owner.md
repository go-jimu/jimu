# Every table names its owner, and every patch says why

Each `CREATE TABLE` in `migrations/<db>/schema.sql` sits under a comment
block with `-- Owner: <name>`, where the name is the bounded context under
`internal/business` or the package under `internal/pkg` that alone maps the
table. Ownership is what lets `schema/table-owner-exclusive` and review keep
one context's data in that context.

Each change appended to `migrations/<db>/patches/*.sql` opens with three
comment lines: `-- Intent:` (what the change is for), `-- Compatibility:`
(why running code keeps working during the rollout) and `-- Reversal:` (the
statements that undo it). A release reads these to decide order and
rollback.

The check is lexical: a comment block is the comments between the previous
statement's `;` and `CREATE TABLE`.

## Example

```sql
-- Owner: order
-- The Order Aggregate.
CREATE TABLE `order` (
  `id` varchar(36) NOT NULL COMMENT 'Order UUIDv7',
  ...
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Orders';
```

```sql
-- Intent: orders carry a delivery note.
-- Compatibility: the column has a default, so running code keeps working.
-- Reversal: ALTER TABLE `order` DROP COLUMN `note`;
ALTER TABLE `order` ADD COLUMN `note` varchar(255) NOT NULL DEFAULT '' COMMENT 'Delivery note';
```

The DO that maps the table lives in the owner:

```go
// internal/business/order/infrastructure/do.go
func (orderDO) TableName() string { return "order" }
```

## Moving existing code

- Add `-- Owner:` above each table; when two contexts map one table, pick the
  context whose invariants the rows protect and give the other a read
  through its contract.
- An owner that names neither a context nor an `internal/pkg` package is a
  typo or a renamed package: use the current directory name.
- Patches only grow, so add the missing headers above the statements of the
  change in the same file rather than editing applied statements.

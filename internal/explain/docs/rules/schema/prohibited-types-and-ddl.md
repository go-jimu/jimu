# MySQL schemas use exact types and plain tables

Columns hold amounts as `decimal(p,s)` or `bigint` minor units, states as
`tinyint` with Go constants or `varchar`, and time as `bigint` epoch
milliseconds or `date`. Tables refer to each other by ID columns whose
integrity the owning context keeps in code, and behaviour lives in Go use
cases and projection tables. Exact types keep money and time free of
rounding and time-zone drift; plain tables keep every write visible in the
code that makes it.

This is a keyword precheck over `schema.sql` of MySQL databases (directory
`migrations/mysql*`, or tables with `ENGINE=InnoDB`). It flags `FLOAT`,
`DOUBLE`, `REAL`, `ENUM`, `SET`, `TIMESTAMP` and `DATETIME` column types,
`FOREIGN KEY` and `REFERENCES` clauses, and `CREATE TRIGGER`, `PROCEDURE`,
`FUNCTION`, `VIEW` or `EVENT`. The skeleton's `make integration` confirms the
physical column types against a real MySQL.

## Example

```sql
CREATE TABLE `payment` (
  `id` varchar(36) NOT NULL COMMENT 'Payment UUIDv7',
  `account_id` varchar(36) NOT NULL COMMENT 'Account that pays',
  `amount_cents` bigint NOT NULL COMMENT 'Amount in cents',
  `state` tinyint unsigned NOT NULL COMMENT '1 open, 2 paid',
  `paid_at` bigint NOT NULL DEFAULT '0' COMMENT 'Payment time in Unix milliseconds; 0 while open',
  ...
```

```go
type PaymentState uint8

const (
	PaymentOpen PaymentState = 1
	PaymentPaid PaymentState = 2
)
```

## Moving existing code

- Convert a column with a new column, a backfill and a switch in the
  expand/contract steps (`go tool jimu explain expand-contract`), each
  appended to a patch.
- Replace a foreign key with a check in the use case that writes the row;
  drop the constraint in a patch.
- Move a trigger's work into the use case, a view into a query repository,
  and an event or procedure into a task.

# Persistence and schema

Each table belongs to the one context or `internal/pkg/runtime` capability that
maps it, named by `-- Owner:` in `migrations/<db>/schema.sql`, the complete
current schema; a change also appends its statements to a patch, and
`make integration` checks that the patches rebuild `schema.sql`.

## Schema layout

`lint`, `add` and `make integration` read the schema at one place, so the
layout is fixed and has no setting. `<db>` is the service's database,
`mysql` or `postgresql`: `migrations/<db>/schema.sql` holds its tables and
`migrations/<db>/patches/*.sql` its changes, each headed by `Intent`,
`Compatibility` and `Reversal`. A service that keeps its schema elsewhere
runs no schema rule, and a full `lint` run says so. To adopt the layout,
move the schema there and name each table's `-- Owner:` and, for a table that is no aggregate, its
`-- Role:` (`schema/columns-by-table-role`); then point the scripts and
tests that load the schema at the new files.

## Read models

Data in the context's own tables, even across aggregates, is one SQL
statement in the query repository. Another context's data, or an expensive
aggregate, becomes a projection table owned by the reading context, kept
current by a must-run event or message handler and marked
`-- Role: projection`. A caller that must see its own write gets the
written state back from the write use case.

## Expand contract

A schema change ships in steps that each run beside the previous
deployment: expand (a patch adds the column or table, nullable or
defaulted), migrate (code writes both shapes and reads the new one with a
fallback; a backfill fills old rows), then contract (a later patch drops
the old shape once every running version uses the new one). Public,
integration and task contracts grow the same way (`contract/breaking`).

```sql
-- Intent: record the order's currency.
-- Compatibility: nullable; the running version ignores it.
-- Reversal: ALTER TABLE `order` DROP COLUMN `currency`.
ALTER TABLE `order` ADD COLUMN `currency` VARCHAR(3) NULL COMMENT 'ISO 4217';
```

## schema/table-owner

A table without a valid `-- Owner:` in `schema.sql` leaves open whose model
it stores. Which context or runtime module alone writes these rows? Name it
above `CREATE TABLE`.

## schema/table-owner-exclusive

An xorm DO mapping another context's table shares one persistence model across a
boundary. Does this context need its own copy of the facts, or the owner's
answer? A copy is a projection table fed by the owner's events; an answer
comes through the owner's contract from a Port adapter. When this context
alone maps the table, the `-- Owner:` moves to it.

## schema/sql-cross-owner

Constant SQL or a `go-sqlbuilder` table call in a context or runtime package
naming another owner's table reads across the boundary
`schema/table-owner-exclusive` guards for xorm DOs, and is answered the same
way; without xorm (`database/sql` on MySQL and `pgx` on PostgreSQL), where SQL
alone names tables, it holds table ownership by itself. The scan reads the table
after `FROM`, `JOIN`, `INTO` and `UPDATE` in constant strings and the table
arguments of `go-sqlbuilder` calls, so prose such as "data from invoice" can
match: record such a finding as an exemption.

## schema/columns-by-table-role

A table lacking `version` or timestamps is an aggregate missing its
concurrency columns, or rows of another role left unmarked. What does each
row hold? `-- Role:` above `CREATE TABLE` names it:

- `aggregate`, the default when the line is absent: the generated
  schema's standard columns;
- `child`: an aggregate's child entities, such as `order_items`, saved with
  the root whose `version` covers them; any columns, composite keys
  included;
- `append-only`: rows only inserted, such as an audit log; `id` and
  `created_at`;
- `projection`: a read model (see `read-models`), or rows another program
  writes and the service only reads; any columns.

```sql
-- Owner: order
-- Role: child
CREATE TABLE `order_items` (
```

The key column is named `id`, whatever its type. A key under another name,
such as `project_id`, is renamed in `expand-contract` steps; a second `id`
beside it would identify the row twice.

## xorm/do-has-table-name

A struct xorm inserts, updates or reads by key is a table row; declared
outside infrastructure or without `TableName() string`, its table is
implicit or its persistence model sits in another layer. Which repository
maps the table? Declare the row in that repository's infrastructure package
with `TableName()`; query result shapes need none.

## ddd/cqrs-query-read-only

A query holding a Transactor, dispatcher, idempotency guard, task enqueuer,
inbox or domain repository writes on the read path. Is it a read or a use case? Reads keep
the generated `application/query` shape; anything that changes state is a
use case.

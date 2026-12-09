# Persistence and schema

Each table belongs to the one context or `internal/pkg` capability that
maps it, named by `-- Owner:` in `migrations/<db>/schema.sql`, the complete
current schema; a change also appends its statements to a patch, and
`make integration` checks that the patches rebuild `schema.sql`.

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

## schema/layout-and-owner

A table without a valid `-- Owner:` leaves open whose model it stores.
Which context alone writes these rows? Name it above `CREATE TABLE`, and
head each patch segment like the example above.

## schema/table-owner-exclusive

A DO or constant SQL naming another context's table shares one persistence
model across a boundary. Does this context need its own copy of the facts,
or the owner's answer? A copy is a projection table fed by the owner's
events; an answer comes through the owner's contract from a Port adapter. When this
context alone maps the table, the `-- Owner:` moves to it.

## schema/naming-and-comments

Tables are lower snake_case and singular, indexes `idx_<columns>` or
`uniq_<columns>`, and every table and column has a `COMMENT`.

## schema/prohibited-types-and-ddl

MySQL columns use exact types: `decimal` or `bigint` minor units for money,
`tinyint` or `varchar` for states, `bigint` epoch milliseconds or `date`
for time. Tables refer to each other by ID columns whose integrity the
owning context keeps in code, so a context can take its tables with it, and
behaviour such as triggers or views becomes use cases or projection tables.

## schema/columns-by-table-role

A table lacking `version` or timestamps is an aggregate missing its
concurrency columns, or an unmarked read model. Does it hold an aggregate's
state or a projection? Aggregate tables carry the generated schema's
standard columns; projections declare `-- Role: projection`.

## schema/do-ddl-and-capability-sync

Every DO field maps a column of its table, and each contrib store the
service uses has its table as the store's `Schema()` defines it, so the
code and `schema.sql` describe one database.

## sql/no-orm-autosync

`schema.sql` and its reviewed patches are the one source of the schema;
xorm `Sync` and `CreateTables` and their variants serve tests and test
support packages.

## sql/query-shape

SQL literals name their columns, list `INSERT` columns, update and delete
by primary key after selecting the IDs (in place of `JOIN` or `LIMIT`), and
match `LIKE` by prefix, so queries survive schema changes and table growth.

## xorm/quoted-column-tag

An `xorm` tag is `-`, `'col'` or `'col' pk`, because bare words switch on
xorm features (`version` turns on optimistic locking) where repositories
set versions and timestamps explicitly. `--fix` quotes plain column tags.

## xorm/do-has-table-name

A struct with `xorm` tags drifted from the generated `do.go`, which keeps
DOs in infrastructure with a `TableName() string`.

## ddd/cqrs-query-read-only

A query holding a Transactor, dispatcher, idempotency guard or domain
repository writes on the read path. Is it a read or a use case? Reads keep
the generated `application/query` shape; anything that changes state is a
use case.

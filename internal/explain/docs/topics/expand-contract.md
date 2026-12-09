# Expand and contract

A change to a schema or a contract ships in compatible steps: expand to
accept both the old and the new shape, migrate readers and writers and data,
then contract by removing the old shape once nothing uses it. Every
deployment along the way runs beside the previous one, so rollouts and
rollbacks stay safe.

## Schema

1. Expand: a patch adds the new column or table, nullable or defaulted;
   `schema.sql` shows the new state. The patch opens with Intent,
   Compatibility and Reversal.
2. Migrate: code writes both shapes and reads the new one with a fallback; a
   backfill fills old rows.
3. Contract: once every running version uses the new shape, a later patch
   drops the old column.

## Contracts

- `private` contracts change with the deployment; their callers deploy
  together.
- `public`, `integration` and `task` contracts only grow compatibly: add
  fields and RPCs, keep field numbers and meanings.
- A break becomes a new package version (`v2`) beside `v1`; both are served
  until every consumer has moved, then `v1` is removed. `contract/breaking`
  checks this with `buf breaking` and takes no exemptions.

## Shape in go-jimu

```sql
-- Intent: record the order's currency.
-- Compatibility: nullable; old code ignores the column.
-- Reversal: ALTER TABLE `order` DROP COLUMN `currency`.
ALTER TABLE `order` ADD COLUMN `currency` VARCHAR(3) NULL COMMENT 'ISO 4217 code';
```

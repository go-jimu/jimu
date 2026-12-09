# SQL literals keep an explicit, index-friendly shape

SQL written in Go names the columns it reads and writes, updates and
deletes rows by key, and matches `LIKE` by prefix. Queries then keep
working when columns are added, use the indexes the schema declares, and
lock only the rows they change.

## Example

```go
const listUsers = "SELECT id, name, email FROM user WHERE name LIKE ? ORDER BY id LIMIT ?"
const insertUser = "INSERT INTO user (id, name, email, version) VALUES (?, ?, ?, ?)"
const purgeExpired = "DELETE FROM session WHERE id IN (?, ?, ?)"
```

## Moving existing code

- `SELECT *`: list the columns the code reads.
- `INSERT ... VALUES` without columns: list them.
- `UPDATE`/`DELETE` with `JOIN` or `LIMIT`: select the IDs first, then
  update or delete by primary key in batches.
- `LIKE '%term%'`: match a prefix (`term%`), or move the search to a
  search index.

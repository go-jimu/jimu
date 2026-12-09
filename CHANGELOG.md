# Change log

## v0.2.0

- Added: `jimu new <module>` creates a service from the embedded base
  skeleton (ConnectRPC, MySQL, in-memory Domain Event dispatcher; no
  bounded context, no local proto, no deployment manifests) in a new
  directory named after the module's last element (`--dir` overrides). It
  plans every file first (`--dry-run` lists them), writes only into a
  directory that does not exist yet, runs `go mod tidy` and `go build`,
  and removes the directory when either fails. `--json` structures the
  result and the diagnostics. The service pins jimu as a Go tool and ships
  a Makefile (`make verify`, `make integration`) and a CI workflow running
  both; jimu writes no `AGENTS.md` or `CLAUDE.md`, and `new` names
  `go tool jimu explain workflow` among its next steps.
- Added: the skeleton is layered for the capabilities and contexts to come:
  a layer creates its own files and fills slots the base opens. A golden
  txtar file pins the base output, and `make e2e` (in CI) runs `new`, then
  the service's `make verify` and `make integration`.
- Added: `jimu new --with outbox,idempotency,messaging,tasks` adds
  capabilities as layers: each brings its `internal/pkg` package
  (`outbox`, `idempotency`, `messagebus`, `task`) with its tests, its
  `main.go` module and `Option` field, its `defaults.yml` section and its
  `schema.sql` tables; a capability not chosen leaves no trace.
  `messaging` implies `outbox`; an unknown capability exits 2. `--json`
  reports the resolved capabilities. A golden txtar file pins each of the
  12 combinations, and `make e2e` runs every one.
- Added: the skeleton's `make integration` checks the schema: the
  merge-base `schema.sql` (`SCHEMA_BASE`, set by CI to the pull request's
  base branch) plus the text the patches gained since must build what
  `schema.sql` builds, and `information_schema` must show only the allowed
  physical properties. This ships `schema/mysql-storage-and-collation` and
  `schema/index-caps` as stable; see `docs/rules.md`. Capabilities with
  tables test them against the contrib store schema.
- Added: the skeleton's CI runs `make vulncheck`, which runs govulncheck
  with `go run`, so it stays out of the service's `go.mod`.

## v0.1.0

- Changed (breaking): replaced the 2022 interactive prototype, which
  downloaded the template's master branch and rewrote its module path, with
  the skeleton of the planned CLI. `new`, `add`, `lint` and `explain` exist
  and report that they are not implemented yet; see `docs/architecture.md`
  for the design and `docs/rules.md` for the rule catalog and its status.

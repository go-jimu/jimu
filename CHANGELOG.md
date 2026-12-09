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

## v0.1.0

- Changed (breaking): replaced the 2022 interactive prototype, which
  downloaded the template's master branch and rewrote its module path, with
  the skeleton of the planned CLI. `new`, `add`, `lint` and `explain` exist
  and report that they are not implemented yet; see `docs/architecture.md`
  for the design and `docs/rules.md` for the rule catalog and its status.

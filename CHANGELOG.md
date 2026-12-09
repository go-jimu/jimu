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
- Added: `go tool jimu add <name>` adds a bounded context: a domain
  Aggregate with a factory, `Validate()`, one Domain Event and a
  Repository; the `Create<Aggregate>` use case saving and dispatching in
  one transaction; a query read side; MySQL infrastructure on
  `DB.Session(ctx)`; a ConnectRPC handler bound through `fx.Invoke` in
  `<name>.go`; one example test per layer. By default it writes
  `proto/<name>/private/v1/<name>_api.proto` (and `buf.yaml`,
  `buf.gen.yaml` when absent) and runs `buf generate --path proto/<name>`;
  `--contract <import path>` binds a generated contract from a required
  IDL module instead, with a handler method per contract method (unary and
  streaming, messages from other packages) returning `CodeUnimplemented`;
  a message package leads to its connect subpackage, `--service` picks
  among several services, and a contract generated for another connect
  major version exits 2. It appends the table to `schema.sql`, inserts
  `<name>.Module` before `pkg.Lifecycle` in the entry's `main.go`, and
  requires the modules the context imports with `go get`. `--cmd` and
  `--db` pick the entry and database when there are several. It exits 2
  without writing when `main.go`, `schema.sql`, `go.mod` or `go.sum` have
  uncommitted changes, or when `buf` is missing or older than the
  Makefile's `BUF_VERSION` (with the install command). It builds only the
  entry and the new context; on failure it removes what it created and
  restores every modified file byte for byte. `--dry-run` lists every
  change and command; `--json` structures the output. `make e2e` runs
  `new`, `add order`, `add --contract` against a test IDL module, and the
  service's `make verify` and `make integration`.

## v0.1.0

- Changed (breaking): replaced the 2022 interactive prototype, which
  downloaded the template's master branch and rewrote its module path, with
  the skeleton of the planned CLI. `new`, `add`, `lint` and `explain` exist
  and report that they are not implemented yet; see `docs/architecture.md`
  for the design and `docs/rules.md` for the rule catalog and its status.

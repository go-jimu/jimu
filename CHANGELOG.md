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
  `schema/index-caps`; see `docs/rules.md`. Capabilities with
  tables test them against the contrib store schema.
- Added: the skeleton's CI runs `make vulncheck`, which runs govulncheck
  with `go run`, so it stays out of the service's `go.mod`.
- Added: the skeleton's `make lint` runs golangci-lint after
  `go tool jimu lint`, through `go run` at `GOLANGCI_LINT_VERSION`
  (v2.15.0), with a `.golangci.yml` carrying the general Go checks jimu
  leaves to it: `forbidigo` asks for `uuid.NewV7` over `uuid.New` and
  `uuid.NewString`, `depguard` names the successor of each retired module
  (`github.com/pkg/errors` and others) and keeps test support packages
  (`mysqltest`, the components `*test` packages, `net/http/httptest`) in
  `_test.go` files and other test support packages, and `gosec` checks
  `http.Server` timeouts only (G112, G114). Integration-tagged files are
  linted too. Skeleton tests now close what they open with checked or
  explicitly discarded errors and use `attribute.Value.String`.
- Added: `jimu new --owner @org/team` (or `@user`) writes
  `.github/CODEOWNERS` naming that owner for `jimu.lint.json`, the
  `Makefile`, `.github/` and `migrations/`; without `--owner` no
  CODEOWNERS is written, and a value in neither form exits 2.
- Added: for the table it appends to `schema.sql`, `jimu add` also writes
  `migrations/<db>/patches/<NNNN>_create_<name>.sql`, numbered after the
  highest existing patch and headed by `Intent`, `Compatibility` and
  `Reversal`, so the merge-base schema plus the patches still builds
  `schema.sql` and existing databases gain the table. A failed `add`
  removes the patch with the rest; the `add` end-to-end test runs the
  schema replay check again.
- Added: `jimu lint` runs the rules on a service. It loads packages with
  the `integration` build tag and test files, builds the project model
  (package roles, capabilities, known components symbols, contracts
  recognised from generated-code headers and embedded descriptors), runs
  each rule per package in parallel, and on a full run (`./...` from the
  module root) runs global rules and checks exemptions. Findings print as
  text or `--json` with an `explain` pointer; `--rules` selects rules or
  `group/*`; exit codes 0, 1, 2.
- Added: exemptions in `jimu.lint.json` with rule, scope (package, file,
  `file:Symbol`, `table:<name>`), count, reason and optional `until`. Full
  runs fail on stale and over-count entries; an expired entry fails a change
  touching its scope (compared with `--base`, default
  `origin/$GITHUB_BASE_REF` or `origin/HEAD`) and warns otherwise;
  `contract/*` entries are rejected.
- Added: `jimu explain` lists the documents, judgment topics and rule
  groups; prints a group's rules, a rule's metadata with its section of a
  principle document, a whole document, or a topic. The documents are
  `workflow` and one per DDD principle (layers, aggregates, transactions,
  events, contexts, persistence, runtime), under 6,000 words in all; the
  judgment topics (aggregate boundaries, best-effort vs must-run, optimistic
  vs pessimistic locking, ports, read models, polling deadlines,
  expand/contract) are sections of them.
- Added: every diagnostic leads from what was found to the abstraction it
  reveals as missing or misplaced, the DDD principle behind the rule, and
  the design change that resolves it; engineering rules (tooling, security,
  hygiene) state the target instead. Tests check every rule's messages and
  its explain section against this shape.
- Added: `arch/context-isolation`,
  `arch/layer-direction`, `arch/domain-denylist`,
  `arch/core-no-contrib-or-sdk`, `arch/provider-placement`,
  `arch/contract-visibility`, `arch/entrypoint-and-pkg-isolation`,
  `arch/no-generic-package-names`, `arch/forbidden-deps` and
  `test/no-prod-import-test-pkgs`, all through the import policy table. They
  check production files; `arch/forbidden-deps` checks test files too.
- Changed: `arch/contract-visibility` costs `syntax`, since contracts are
  recognised from generated files without type checking; the rules' Checks
  texts in `docs/rules.md` state the target layout. `arch/core-no-contrib-or-sdk`
  also keeps `net/http` out of application, as the template's architecture
  test did.
- Changed: `arch/contract-visibility` accepts an unconventionally named
  external contract in the context module `<ctx>.go` too, which registers
  the handler serving it, as `add --contract` writes.
- Changed: rules, diagnostics and `explain` use the ddd-expert vocabulary
  (Domain-owned Port, Application Port with the `Port` suffix, Port adapter
  in infrastructure) and judge contracts and clients by layer, never by
  file name: `arch/contract-visibility` accepts other contexts' private,
  public and integration contracts in any infrastructure file,
  `arch/provider-placement` accepts connect clients anywhere in
  infrastructure, and `message/publisher-placement` accepts
  `message.Publisher` anywhere in infrastructure; no rule asks for
  `<other>_acl.go`. The `port-and-acl` topic is now `ports`.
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
- Added: the lint project model reads artifact facts: `schema.sql` and
  patches (lexical; generated columns, partitions, prefix or descending
  indexes and escaped quotes read cleanly, unknown clauses are skipped),
  `-- Owner:` and `-- Role:` annotations, `configs/<entry>/defaults.yml`
  (with `${VAR:default}` defaults), local `.proto` files, `gen/` headers,
  `go.mod`, `buf.yaml`, `BUF_VERSION` and `README.md` headings. The
  `schema`, `MySQL` and `local contracts` capabilities come from them.
- Added: `schema/layout-and-owner`,
  `schema/table-owner-exclusive`, `schema/naming-and-comments`,
  `schema/prohibited-types-and-ddl`, `schema/columns-by-table-role`,
  `schema/do-ddl-and-capability-sync`, `config/capability-and-topics-sync`,
  `config/timeout-budgets`, `proto/layout-and-no-internal`,
  `proto/public-no-secret-fields` and `hygiene/readme-pointers`, as global
  rules that join artifact facts with facts from Go code (full runs only).
  Constant-SQL table names in `schema/table-owner-exclusive` are warnings
  (heuristic) in an error rule.
- Added: `contract/breaking` runs `buf breaking`
  against the merge-base of `--base` for local public, integration and task
  contracts, with `subdir=` for a module below the git root. A missing or
  older buf than the Makefile's `BUF_VERSION` exits 2 with the install
  command; without a merge-base it warns on stderr and skips.
- Changed: `docs/rules.md` Checks of `schema/prohibited-types-and-ddl`,
  `proto/layout-and-no-internal`, `contract/breaking` and
  `proto/public-no-secret-fields` state the target; `config/timeout-budgets`
  is active with `outbox`, `idempotency` or `messaging`.
- Fixed: the test variant of a `main` package with tests (go/packages leaves
  its `ForTest` empty) replaces the plain package, so `cmd/*` is analysed
  once and its diagnostics are not doubled.
- Added: the symbol policy, tag policy and registered-value mechanisms, each
  a table of rows: a symbol row names known symbols and the package roles
  where using them is reported; a tag row names a struct-type predicate and
  the tag check; a registered value names the call arguments or struct
  fields that register it, an optional format, and is checked constant per
  package and unique in the repository in the global phase. A constant
  returned by a function such as a handler's `Name()` counts as constant.
- Added: `jimu lint --fix` applies the fixes of rules marked safe, lints
  again and reports the remaining diagnostics with the number fixed
  (`fixed` in `--json`).
- Added: `tx/no-raw-db-in-business`,
  `tx/app-transactor-only`, `message/publisher-placement`,
  `task/no-exec-info-in-domain`, `ddd/uuid-v7-only` (safe fix to
  `uuid.Must(uuid.NewV7())`), `ddd/cqrs-query-read-only`,
  `ddd/transport-thin-adapter`, `sql/no-orm-autosync` and
  `log/use-ctx-and-logging-error` through the symbol policy;
  `outbox/event-json-tags`, `idempotency/snapshot-json-tags`,
  `xorm/quoted-column-tag` (safe fix quoting plain column names),
  `xorm/do-has-table-name`, `ddd/no-infra-tags-in-domain` and
  `ddd/no-validate-tags-outside-domain` through the tag policy;
  `outbox/handler-name-unique`, `idempotency/scope-unique`,
  `inbox/consumer-unique`, `task/kind-unique-and-periodic` and
  `lifecycle/no-go-or-init-in-business` through registered values, whose
  duplicates a full run reports at every site.
- Changed: the Checks texts of these rules in `docs/rules.md` state the
  target; `outbox/handler-name-unique` covers `outbox.NewHandler` too, and
  `lifecycle/no-go-or-init-in-business` costs `types`, since it resolves
  `pkg.Runtime` and `pkg.Background` by type.
- Changed: the skeleton's ConnectRPC server logs its start with
  `InfoContext`, as `log/use-ctx-and-logging-error` asks.
- Added: the transaction-region analysis. Built once per package with SSA
  and shared by every rule that needs it, it finds the callbacks of
  `Transactor.Within`, `Manager.Within`/`WithinOrJoin`,
  `idempotency.DoWithin`, `Guard.ExecuteWithin` and `inbox.Within`/`JoinTx`
  and follows them into the package's private functions, methods and
  closures, tracking which ctx carries the transaction; a call moved into a
  helper is still inside the region.
- Added, on transaction regions:
  `tx/no-nested-within`, `tx/single-aggregate-per-within`,
  `tx/no-background-ctx-in-within`, `tx/no-external-io-in-within`,
  `outbox/dispatch-inside-tx` and `outbox/markdone-tail`.
- Added, as custom analyzers:
  `wiring/context-module-shape`, `wiring/handlers-bound-in-module`,
  `lifecycle/last-in-fx-options`, `ddd/handler-single-delegation`,
  `ddd/aggregate-mutate-via-methods`, `ddd/no-literal-aggregate-new`,
  `ddd/pure-mapping`, `ddd/no-stale-aggregate-reuse`,
  `ddd/convert-copy-mutable-fields`, `ddd/port-no-lifecycle-methods`,
  `ddd/outcome-unknown-before-cancel`, `ddd/interface-compile-assertion`,
  `ddd/no-wrapper-for-adopted-contracts`, `outbox/event-validate-receiver`,
  `outbox/publish-pure-translation`, `idempotency/fingerprint-no-secret`,
  `async/middleware-order`, `retry/predicate-safety`, `fsm/contract-rules`,
  `err/oops-no-double-wrap`, `log/no-pii-in-logs-or-oops`,
  `log/no-log-and-return-or-silent-drop`,
  `runtime/connect-server-hardening`, `runtime/no-log-full-option` and
  `sql/query-shape`. The DDD model rules apply to aggregates, domain structs
  holding `event.Events` or `event.Collection`; `err/oops-no-double-wrap`
  reports a wrap of an error the module already wrapped at its origin, and
  accepts the first wrap of a library error a private helper passes through.
  `sql/query-shape` activates with the `schema` capability.
- Added: `ddd/one-port-per-authority` (warning) groups a context's Ports by
  owning layer (domain, application) and authority, the contract or client
  module their infrastructure adapters depend on, and reports each Port of
  a group with more than one, as when one adapter implements several Ports:
  Ports follow the collaborator and expose its capabilities as methods.
  Adapters reaching only `net/http`, persistence and go-jimu components are
  not judged. The project model records the module of each imported
  package for it.
- Added: `health/retracted-deps` asks the module
  proxy (`go list -m -u -retracted`) about the go-jimu modules and jimu a
  service selects on every full run: a `[critical]` retraction fails every
  run, another retraction fails a change to `go.mod` and warns otherwise,
  and a `Deprecated` notice warns; each finding carries the rationale and
  the `go get` command. Replaced modules are skipped, `GOPROXY=off` skips
  the check, an unreachable proxy warns locally and fails with `CI=true`,
  and partial runs never touch the network.
- Added: `jimu lint` caches each package's results in
  `os.UserCacheDir()/jimu` (`JIMU_CACHE` names another directory, `off`
  disables it), keyed by jimu version, rule set, project model and the hash
  of the package and its dependencies. An unchanged second run reads no
  source; editing a package re-analyses it and its dependents. The load
  mode is the union of the active rules' costs: syntax-only runs never
  type-check, and packages are parsed only on a cache miss. `--fix`
  analyses every package, since fixes are not cached.
- Added: the skeleton's `make verify` runs `make lint`
  (`go tool jimu lint ./...`), so a new service checks itself with the jimu
  version it pins; `make e2e` runs it for every capability combination.
  The skeleton CI's verify job checks out the full history, so lint's
  merge-base comparisons (`contract/breaking`, expired exemptions,
  `go.mod` retractions) run in CI.
- Added: a rule's severity is fixed and is its only dimension: `error`
  fails lint, `warning` informs, as `docs/rules.md` lists; there is no
  experimental stage and `docs/rules.md` Status is `implemented` or
  `planned`. A renamed rule keeps its old ID in `Rule.Aliases`; `--rules`,
  `explain` and `jimu.lint.json` accept the alias and print a notice naming
  the current ID.
- Fixed: `add` reads go.mod and `BUF_VERSION` through the project model,
  so a Makefile pinning buf with `?=`, `:=` or `=` is honoured by `add` as
  by `contract/breaking`; both check buf through one toolchain check, and
  a skeleton Makefile without `BUF_VERSION` is an error instead of a
  silently skipped check.
- Fixed: lint stops on files it cannot read where it used to treat them
  as empty: a Go file whose generated-code header decides contract
  recognition, and the context directories `wiring/context-module-shape`
  looks for a root package in, which the project model now records
  (`Artifacts.BusinessDirs`) for partial runs too.
- Fixed: `CI=true` no longer passes what lint could not check. Without a
  merge-base, `contract/breaking` and an expired `jimu.lint.json` entry
  are environment errors (exit 2) instead of a warning, and contracts that
  `buf` cannot compile are an environment error carrying buf's message
  instead of a `contract/breaking` finding. On a push the default `--base`
  is `origin/$GITHUB_REF_NAME`, since actions/checkout sets no
  `origin/HEAD`. One usage error (`internal/usage`) marks the usage errors
  of `new`, `add`, external contracts and missing tools for exit 2.
- Fixed: `health/retracted-deps` treats a retraction as critical only when
  its own rationale starts with `[critical]`, so a rationale that mentions
  the word, or another retraction of the same version, no longer fails
  every run.
- Fixed: the skeleton's `make integration` runs only the tests declared in
  files behind `//go:build integration`, passed to `go test -run`, instead
  of every unit test again.
- Fixed: `add` with a local contract exits 2 before writing when the
  service's `buf.gen.yaml` sets `clean: true`, since `buf generate --path`
  would then delete the code generated for every other contract.
- Added: jimu's CI runs `make budget`: it adds jimu to a checkout of the
  template, fails when that brings more than three modules into its
  `go.mod`, and fails when the service's `go` directive or a module jimu
  requires (`x/tools` among them) needs a Go newer than 1.26.

## v0.1.0

- Changed (breaking): replaced the 2022 interactive prototype, which
  downloaded the template's master branch and rewrote its module path, with
  the skeleton of the planned CLI. `new`, `add`, `lint` and `explain` exist
  and report that they are not implemented yet; see `docs/architecture.md`
  for the design and `docs/rules.md` for the rule catalog and its status.

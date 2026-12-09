# Rules

The catalog of `jimu lint` rules: the v1 baseline from go-jimu/jimu#2 plus
the rules decided in go-jimu/jimu#1. IDs are `group/name` and are a public
contract once released: never removed; a renamed rule keeps its old ID as
an alias (`Rule.Aliases`), which `--rules`, `explain` and `jimu.lint.json`
still accept with a notice naming the current ID.

Columns:

- **Mechanism**: the engine mechanism that carries the rule (see
  [architecture.md](architecture.md#lint-engine)): `import`, `symbol`, `tag`,
  `registry` (registered values), `tx` (transaction regions), `artifact`
  (artifact join), `custom`, `buf`, `network`.
- **Cost**: what the rule needs loaded: `syntax`, `types`, `ssa`,
  `artifacts`, `network`.
- **Severity**: fixed per rule. `error` fails lint, `warning` informs.
  A rule ships once its false positives are fixed; a service adopting it
  records existing findings in `jimu.lint.json` (reason and `until`).
- **When**: `always`, or the capability or known symbols that activate it.
- **Status**: `implemented` or `planned`; the Superseded table lists
  candidates replaced by a mechanism and never shipped.

Rules whose mechanism is `integration test` are tests in the skeleton
(`internal/pkg/database/mysqltest`, run by `make integration`) rather than
`jimu lint` checks. A service owns them from `new` on and a jimu upgrade
does not change them.

The registry in `internal/rules` is the source for the `jimu lint` rules: a
test fails when a registered rule's row here differs from its metadata
(Checks, Severity, Mechanism, Cost, When, Status), or when a lint rule's row
that is not `planned` has no registered rule. Update the row in the same
change as the rule.

## arch: architecture and dependency boundaries

| ID | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|
| `arch/context-isolation` | `internal/business/<A>` reaches `<B>` through `<B>`'s published contracts; `<B>`'s packages and task contract stay inside `<B>` | error | import | syntax | always | implemented |
| `arch/layer-direction` | dependencies point inward: domain imports its own domain; application imports domain and its ports; transport imports application and domain; infrastructure imports domain and application | error | import | syntax | always | implemented |
| `arch/domain-denylist` | domain imports its own packages, value and algorithm libraries, and components `event`, `fsm`, `validation`; contracts, `go-jimu/contrib`, `internal/pkg`, components runtime packages, `database/sql`, `net/http`, `log`, `log/slog` and RPC, ORM, broker, DI or OTel SDKs belong to outer layers | error | import | syntax | always | implemented |
| `arch/core-no-contrib-or-sdk` | application and transport depend on components contracts, leaving `go-jimu/contrib` and storage, messaging or task drivers to infrastructure and `internal/pkg`; application leaves `net/http` to infrastructure Port adapters, and `components/message` (except `message/inbox`) and `event/outbox/publish` to `infrastructure/publication` | error | import | syntax | always | implemented |
| `arch/provider-placement` | kafka/franz-go live in `internal/pkg/messagebus`; asynq/redis in `internal/pkg/task`; xorm/pgx/mysql in infrastructure and `internal/pkg/database`; connect servers in `transport/connectrpc` and `internal/pkg/connectrpc`, clients in infrastructure; fx in `<context>.go`, `internal/pkg`, `cmd` | error | import | syntax | always | implemented |
| `arch/contract-visibility` | private/public contracts live in the owning context's transport and module and in other contexts' infrastructure; integration in the owner's `publication` and others' messagehandler and infrastructure; task in the owner's `application/task` and taskhandler; unconventionally named external contracts in transport, infrastructure and the context module that binds them; `cmd` uses any contract | error | import | syntax | always | implemented |
| `arch/entrypoint-and-pkg-isolation` | `cmd/*` imports context root packages and `internal/pkg`; `internal/pkg/*` serves every context and stays independent of business packages and contracts | error | import | syntax | always | implemented |
| `arch/no-generic-package-names` | contexts hold the conventional layer packages; packages carry the name of what they own rather than `common`, `shared`, `utils`, `models` | error | import | syntax | always | implemented |
| `arch/forbidden-deps` | imports use the maintained successor of a retired module, such as `github.com/samber/oops` for `github.com/pkg/errors` | error | import | syntax | always | implemented |
| `test/no-prod-import-test-pkgs` | `*test` support packages (`mysqltest`, `outboxtest`, `inboxtest`, `idempotencytest`, `transactiontest`) are imported from `_test.go` files | error | import | syntax | always | implemented |

## Reliability contracts and runtime

| ID | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|
| `tx/no-raw-db-in-business` | business code reaches the database through `*jimuxorm.DB` and `DB.Session(ctx)`; `*xorm.Engine`, `*sql.DB` and `*pgxpool.Pool` stay in `internal/pkg/database` | error | symbol | types | transaction | implemented |
| `tx/app-transactor-only` | application depends on the `transaction.Transactor` port; the module provides `*transaction.Manager` behind it | error | symbol | types | transaction | implemented |
| `tx/no-nested-within` | a use case opens one `Within`/`DoWithin`; work that commits on its own runs under `transaction.Detach(ctx)` | error | tx | ssa | transaction | implemented |
| `tx/single-aggregate-per-within` | each `Within` saves one aggregate: one Repository `Save` per transaction | error | tx | ssa | transaction | implemented |
| `tx/no-background-ctx-in-within` | inside a transaction callback, repositories and dispatchers get the callback's ctx | error | tx | ssa | transaction | implemented |
| `tx/no-external-io-in-within` | `Within`/`DoWithin` callbacks hold database writes; `Publish`, `Enqueue`, generated RPC clients and `http.Client` run before the transaction or after commit | error | tx | ssa | transaction | implemented |
| `outbox/event-json-tags` | exported fields of domain types implementing `event.Event` carry explicit snake_case `json` tags | error | tag | types | always | implemented |
| `outbox/event-validate-receiver` | value-type events implementing `Validate() error` use a value receiver | error | custom | types | event | implemented |
| `outbox/dispatch-inside-tx` | `Save` and `DispatchAll` share one `Within`/`DoWithin` | error | tx | ssa | outbox | implemented |
| `outbox/publish-pure-translation` | `publish.Bind` translators read the event alone, leaving `time.Now()` out, and set `OccurredAt` and `Payload` | error | custom | types | outbox | implemented |
| `outbox/handler-name-unique` | `outbox.Bind`, `outbox.NewHandler` and `publish.Bind` handler names are constants, unique in the repository | error | registry | types | outbox | implemented |
| `outbox/markdone-tail` | `outbox.MarkDone(ctx)` is the last step inside the transaction callback | warning | tx | ssa | outbox | implemented |
| `idempotency/snapshot-json-tags` | exported fields of `DoWithin[Res]`/`Do[Res]` results carry explicit `json` tags | error | tag | types | idempotency | implemented |
| `idempotency/fingerprint-no-secret` | `idempotency.Fingerprint` arguments carry request fields other than secrets (`Password`, `Secret`, `Token`, `Credential`) | error | custom | types | idempotency | implemented |
| `idempotency/scope-unique` | `idempotency.Request.Scope` is a constant, unique in the repository | error | registry | types | idempotency | implemented |
| `inbox/consumer-unique` | `inbox.Within`/`JoinTx`/`Middleware` consumer names are constants, unique in the repository | error | registry | types | inbox | implemented |
| `message/publisher-placement` | business code uses `message.Publisher` in infrastructure: `publication` and Port adapters | error | symbol | types | messaging | implemented |
| `task/kind-unique-and-periodic` | `task.Definition.Kind` is unique and matches `<ctx>.<name>.v<N>`; `NewPeriodic` gets a task with a fresh ID per run and its schedule alone, free of `WithProcessAt`, `WithDeadline` and `WithID` | error | registry | types | tasks | implemented |
| `task/no-exec-info-in-domain` | `task.ExecutionInfoFromContext` feeds diagnostics in `transport/taskhandler` and `internal/pkg`; business decisions take their inputs from the task payload | error | symbol | types | tasks | implemented |
| `async/middleware-order` | in `task.Chain`/`message.Chain`, `Logging` and `Observing` wrap `Recover` | error | custom | types | messaging or tasks | implemented |
| `retry/predicate-safety` | `retry.Do`/`DoValue` get `WithIf` or `WithErrors` naming the transient errors; `transaction.ErrOutcomeUnknown` and always-true predicates stay out | error | custom | types | retry | implemented |
| `fsm/contract-rules` | state machines are frozen with `fsm.MustFreeze` in package variables; labels are `<agg>.<state>`; transitions are defined outside infrastructure | error | custom | types | fsm | implemented |
| `lifecycle/last-in-fx-options` | the entry's `Lifecycle` module comes after every capability and context module | error | custom | syntax | always | implemented |
| `lifecycle/no-go-or-init-in-business` | `internal/business` runs background work as runtimes contributed through `pkg.Contribute` and sets up state in constructors, free of `go` statements and `init()`; `Runtime.Name` values are unique | error | registry | types | always | implemented |
| `xorm/quoted-column-tag` | `xorm` tags are `-`, `'col'` or `'col' pk` | error | tag | syntax | xorm | implemented |
| `xorm/do-has-table-name` | structs with `xorm` tags live in infrastructure or `internal/pkg` and implement `TableName() string` | error | tag | types | xorm | implemented |

## DDD model, placement and wiring

| ID | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|
| `wiring/context-module-shape` | each context has `<ctx>.go` exposing `fx.Module("business.<ctx>", ...)`, and `application.go` when it has `application/` | error | custom | syntax | always | implemented |
| `wiring/handlers-bound-in-module` | every eventhandler, messagehandler, taskhandler and connectrpc handler reaches its registration function (`Register*Handler`, `Bind`) through `fx.Invoke` in `<context>.go`; `fx.Provide` alone leaves it unbound | error | custom | types | always | implemented |
| `ddd/handler-single-delegation` | each transport and eventhandler method calls at most one Application or Query method | error | custom | ssa | always | implemented |
| `ddd/uuid-v7-only` | new IDs come from `uuid.NewV7()`, written `uuid.Must(uuid.NewV7())`, in place of `uuid.New()` or `NewString()` | error | symbol | types | always | implemented |
| `ddd/no-infra-tags-in-domain` | domain structs carry domain tags such as `validate`; persistence, config and wire tags (`xorm`, `db`, `gorm`, `sql`, `yaml`, `toml`, `protobuf`) live on infrastructure and contract types; `json` tags mark Domain Events | error | tag | types | always | implemented |
| `ddd/no-validate-tags-outside-domain` | `validate:"..."` tags state business invariants on domain types | error | tag | syntax | always | implemented |
| `ddd/aggregate-mutate-via-methods` | outside domain, aggregates (domain structs holding `event.Events`) change through their methods: assignment, index assignment and address-of on their fields stay in domain | error | custom | types | always | implemented |
| `ddd/no-literal-aggregate-new` | aggregate struct literals live in domain, `infrastructure/convert.go` and `application/assembler.go`; restored values call `Validate()`; new ones use domain factories | error | custom | types | always | implemented |
| `ddd/pure-mapping` | `convert.go` and `assembler.go` map values only: Repositories, Transactors and I/O live in the callers | error | custom | types | always | implemented |
| `ddd/no-stale-aggregate-reuse` | a function saves an aggregate after its last change: once `repo.Save(ctx, agg)` runs, `agg` is only read, assembled or drained | error | custom | ssa | always | implemented |
| `ddd/cqrs-query-read-only` | `application/query` reads through its own query repository; Transactor, Dispatcher, idempotency Guard and domain Repositories belong to use cases | error | symbol | types | always | implemented |
| `ddd/transport-thin-adapter` | transport calls application use cases and queries, which own domain Repositories and the Transactor | error | symbol | types | always | implemented |
| `ddd/port-no-lifecycle-methods` | domain and application ports name business capabilities; `Start`, `Close` and `Shutdown` belong to the runtime in `internal/pkg` | error | custom | types | always | implemented |
| `ddd/outcome-unknown-before-cancel` | connectrpc error mapping matches `transaction.ErrOutcomeUnknown` before `context.Canceled`/`DeadlineExceeded` | error | custom | types | transaction | implemented |
| `ddd/convert-copy-mutable-fields` | `convert.go` copies `[]byte`, slices and maps | warning | custom | types | always | implemented |
| `ddd/interface-compile-assertion` | infrastructure adapters and connectrpc handlers assert `var _ Port = (*impl)(nil)` and `New*` returns the interface | warning | custom | syntax | always | implemented |
| `ddd/no-wrapper-for-adopted-contracts` | code depends on `transaction.Transactor`, `message.Publisher` and `task.Enqueuer` directly rather than on a local interface restating them | warning | custom | types | always | implemented |
| `ddd/one-port-per-authority` | a context reaches each authority, the contract or client module its Port adapters depend on, through one Port per layer (domain, application) named after the channel; adapters reaching only `net/http` stay out of scope | warning | custom | types | always | implemented |

## Errors, logging, observability and security

| ID | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|
| `err/oops-no-double-wrap` | an error becomes an `oops` error once, where it starts; errors returned by the module's own functions pass up unchanged | warning | custom | ssa | always | implemented |
| `log/no-pii-in-logs-or-oops` | `slog`, logger and `oops.With` keys name identifiers and outcomes, leaving secrets and PII (`password`, `token`, `dsn`, `authorization`, `email`, ...) out | error | custom | syntax | always | implemented |
| `log/use-ctx-and-logging-error` | services log through `log/slog`; with a ctx in scope they use the `*Context` or `LogAttrs` forms; errors go through `logging.Error(err)`; keys are snake_case | error | symbol | types | always | implemented |
| `log/no-log-and-return-or-silent-drop` | a function returning an error leaves logging to its caller; best-effort handlers that swallow an error log it | warning | custom | ssa | always | implemented |
| `obs/no-manual-span-in-business` | domain, application and transport import no `go.opentelemetry.io/otel/*` | error | import | syntax | always | planned |
| `runtime/connect-server-hardening` | `http.Server` sets `ReadHeaderTimeout`, `IdleTimeout`, `MaxHeaderBytes`; `otelconnect` wraps the logging carrier interceptor | error | custom | types | always | implemented |
| `runtime/no-log-full-option` | the entry logs chosen `Option` fields one by one, keeping the whole `Option` struct out of logs | error | custom | types | always | implemented |

## Cross-file consistency

| ID | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|
| `schema/layout-and-owner` | every `CREATE TABLE` in `migrations/<db>/schema.sql` has a valid `-- Owner:`; patches carry `Intent`, `Compatibility`, `Reversal` | error | artifact | artifacts | schema | implemented |
| `schema/table-owner-exclusive` | `TableName()` maps only tables the context owns; table names found in constant SQL outside the owner warn (heuristic) | error | artifact | artifacts | schema | implemented |
| `schema/mysql-storage-and-collation` | InnoDB, utf8mb4 and `utf8mb4_unicode_ci` for business tables; store tables match the contrib store (the check accepts `utf8mb4_0900_bin` on any table) | error | integration test | real MySQL | MySQL | implemented |
| `schema/naming-and-comments` | lower snake_case singular table names, `uniq_`/`idx_` indexes, comments on every table and column | error | artifact | artifacts | schema | implemented |
| `schema/prohibited-types-and-ddl` | MySQL schemas use exact types and plain tables: the keyword precheck flags `FLOAT`, `DOUBLE`, `ENUM`, `SET`, `TIMESTAMP`, `DATETIME`, `FOREIGN KEY`, `TRIGGER`, `PROCEDURE`, `FUNCTION`, `VIEW`, `EVENT`; column types are confirmed by the integration test | error | artifact | artifacts | MySQL | implemented |
| `schema/columns-by-table-role` | standard columns (`id`, `version`, `created_at`, `updated_at`, optional `deleted_at`) on aggregate tables; projections opt out with `-- Role: projection` | error | artifact | artifacts | schema | implemented |
| `schema/index-caps` | at most 16 indexes per table, 5 columns per index, 3072-byte keys (InnoDB itself refuses longer keys) | error | integration test | real MySQL | MySQL | implemented |
| `schema/do-ddl-and-capability-sync` | DO columns match the owning table; each enabled store capability has its tables | error | artifact | artifacts | schema | implemented |
| `sql/no-orm-autosync` | the schema comes from `migrations/<db>/schema.sql` and its patches; xorm `Sync`, `Sync2`, `SyncWithOptions`, `CreateTables` and `CreateTable` serve tests and test support packages | error | symbol | types | xorm | implemented |
| `sql/query-shape` | SQL literals name their columns, list `INSERT` columns, update and delete by key without `JOIN` or `LIMIT`, and match `LIKE` by prefix | warning | custom | syntax | schema | implemented |
| `config/capability-and-topics-sync` | `Option` fields, enabled modules and `defaults.yml` sections agree and implement `Validate() error`; `message.Bind` kinds match `kafka.topics` | error | artifact | artifacts | always | implemented |
| `config/timeout-budgets` | `max-poll-records × handler-timeout < 60s`, `idempotency.retention >= lease`, `outbox.max-backoff >= min-backoff`; deployment manifests are out of scope | error | artifact | artifacts | outbox or idempotency or messaging | implemented |
| `proto/layout-and-no-internal` | local contracts live under `proto/<ctx>/{private,public,integration,task}/v<N>` with `go_package` under `<module>/gen`; `gen/` holds only generated code | error | artifact | artifacts | local contracts | implemented |
| `contract/breaking` | `buf breaking` against the merge-base for local public, integration and task contracts (with `#subdir` when the module sits below the git root); `jimu.lint.json` rejects entries for it | error | buf | artifacts | local contracts | implemented |
| `proto/public-no-secret-fields` | public contracts expose what callers may see; `password`, `secret` and `token` fields belong to private contracts | warning | artifact | artifacts | local contracts | implemented |

## Dependency health

| ID | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|
| `health/retracted-deps` | go-jimu modules and jimu stay at versions their authors stand behind: a retraction whose rationale starts with `[critical]` fails every full run, other retractions fail changes to `go.mod` and warn otherwise; `Deprecated` warns | error | network | network | always | implemented |

## Hygiene

| ID | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|
| `hygiene/readme-pointers` | comments citing `"<Heading>" in README.md` point at a real heading | error | artifact | artifacts | always | implemented |

## Superseded

| ID | Replaced by |
|---|---|
| `hygiene/ignore-requires-reason` | The exemption file `jimu.lint.json` requires a reason on every entry; inline `//jimu:ignore` is not supported. |
| `proto/breaking-compat` | `contract/breaking`, so the group that cannot be exempted is one prefix. |

# Rules

The catalog of `jimu lint` rules: the v1 baseline from go-jimu/jimu#2 plus
the rules decided in go-jimu/jimu#1. IDs are `group/name` and are a public
contract once released: never renamed or removed, only deprecated with an
alias.

Columns:

- **Mechanism**: the engine mechanism that carries the rule (see
  [architecture.md](architecture.md#lint-engine)): `import`, `symbol`, `tag`,
  `registry` (registered values), `tx` (transaction regions), `artifact`
  (artifact join), `custom`, `buf`, `network`.
- **Cost**: what the rule needs loaded: `syntax`, `types`, `ssa`,
  `artifacts`, `network`.
- **When**: `always`, or the capability or known symbols that activate it.
- **Status**: `planned`, `experimental` (warns), `stable` (fails),
  `deprecated`, or `superseded` (replaced by a mechanism; never shipped).

Rules whose mechanism is `integration test` are tests in the skeleton
(`internal/pkg/database/mysqltest`, run by `make integration`) rather than
`jimu lint` checks. A service owns them from `new` on and a jimu upgrade
does not change them, so they ship `stable` without an experimental
release.

The registry in `internal/rules` is the source for the `jimu lint` rules: a
test fails when a registered rule's row here differs from its metadata
(Checks, Severity, Mechanism, Cost, When, Status), or when a lint rule's row
that is not `planned` has no registered rule. Update the row in the same
change as the rule.

## arch: architecture and dependency boundaries

| ID | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|
| `arch/context-isolation` | `internal/business/<A>` reaches `<B>` through `<B>`'s published contracts; `<B>`'s packages and task contract stay inside `<B>` | error | import | syntax | always | experimental |
| `arch/layer-direction` | dependencies point inward: domain imports its own domain; application imports domain and its ports; transport imports application and domain; infrastructure imports domain and application | error | import | syntax | always | experimental |
| `arch/domain-denylist` | domain imports its own packages, value and algorithm libraries, and components `event`, `fsm`, `validation`; contracts, `go-jimu/contrib`, `internal/pkg`, components runtime packages, `database/sql`, `net/http`, `log`, `log/slog` and RPC, ORM, broker, DI or OTel SDKs belong to outer layers | error | import | syntax | always | experimental |
| `arch/core-no-contrib-or-sdk` | application and transport depend on components contracts, leaving `go-jimu/contrib` and storage, messaging or task drivers to infrastructure and `internal/pkg`; application leaves `net/http` to infrastructure ACLs, and `components/message` (except `message/inbox`) and `event/outbox/publish` to `infrastructure/publication` | error | import | syntax | always | experimental |
| `arch/provider-placement` | kafka/franz-go live in `internal/pkg/messagebus`; asynq/redis in `internal/pkg/task`; xorm/pgx/mysql in infrastructure and `internal/pkg/database`; connect servers in `transport/connectrpc` and `internal/pkg/connectrpc`, clients in infrastructure ACLs; fx in `<context>.go`, `internal/pkg`, `cmd` | error | import | syntax | always | experimental |
| `arch/contract-visibility` | private/public contracts live in the owning context's transport and module and in other contexts' ACL; integration in the owner's `publication` and others' messagehandler; task in the owner's `application/task` and taskhandler; unconventionally named external contracts in transport, infrastructure and the context module that binds them; `cmd` uses any contract | error | import | syntax | always | experimental |
| `arch/entrypoint-and-pkg-isolation` | `cmd/*` imports context root packages and `internal/pkg`; `internal/pkg/*` serves every context and stays independent of business packages and contracts | error | import | syntax | always | experimental |
| `arch/no-generic-package-names` | contexts hold the conventional layer packages; packages carry the name of what they own rather than `common`, `shared`, `utils`, `models` | error | import | syntax | always | experimental |
| `arch/forbidden-deps` | imports use the maintained successor of a retired module, such as `github.com/samber/oops` for `github.com/pkg/errors` | error | import | syntax | always | experimental |
| `test/no-prod-import-test-pkgs` | `*test` support packages (`mysqltest`, `outboxtest`, `inboxtest`, `idempotencytest`, `transactiontest`) are imported from `_test.go` files | error | import | syntax | always | experimental |

## Reliability contracts and runtime

| ID | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|
| `tx/no-raw-db-in-business` | business code reaches the database through `*jimuxorm.DB` and `DB.Session(ctx)`; `*xorm.Engine`, `*sql.DB` and `*pgxpool.Pool` stay in `internal/pkg/database` | error | symbol | types | transaction | experimental |
| `tx/app-transactor-only` | application depends on the `transaction.Transactor` port; the module provides `*transaction.Manager` behind it | error | symbol | types | transaction | experimental |
| `tx/no-nested-within` | a use case opens one `Within`/`DoWithin`; no nested `Within` without `transaction.Detach(ctx)` | error | tx | ssa | transaction | planned |
| `tx/single-aggregate-per-within` | at most one Repository `Save` per `Within` | error | tx | ssa | transaction | planned |
| `tx/no-background-ctx-in-within` | inside a transaction callback, repositories and dispatchers get the callback's ctx, not an outer ctx, `context.Background()` or `TODO()` | error | tx | ssa | transaction | planned |
| `tx/no-external-io-in-within` | no `Publish`, `Enqueue`, generated RPC client or `http.Client` call inside `Within`/`DoWithin` | error | tx | ssa | transaction | planned |
| `outbox/event-json-tags` | exported fields of domain types implementing `event.Event` carry explicit snake_case `json` tags | error | tag | types | always | experimental |
| `outbox/event-validate-receiver` | value-type events implementing `Validate() error` use a value receiver | error | custom | types | event | planned |
| `outbox/dispatch-inside-tx` | `Save` and `DispatchAll` share one `Within`/`DoWithin` | error | tx | ssa | outbox | planned |
| `outbox/publish-pure-translation` | `publish.Bind` translators do not call `time.Now()` and set `OccurredAt` and `Payload` | error | custom | types | outbox | planned |
| `outbox/handler-name-unique` | `outbox.Bind`, `outbox.NewHandler` and `publish.Bind` handler names are constants, unique in the repository | error | registry | types | outbox | experimental |
| `outbox/markdone-tail` | `outbox.MarkDone(ctx)` is the last step inside the transaction callback | warning | tx | ssa | outbox | planned |
| `idempotency/snapshot-json-tags` | exported fields of `DoWithin[Res]`/`Do[Res]` results carry explicit `json` tags | error | tag | types | idempotency | experimental |
| `idempotency/fingerprint-no-secret` | `idempotency.Fingerprint` arguments name no secret fields (`Password`, `Secret`, `Token`, `Credential`) | error | custom | types | idempotency | planned |
| `idempotency/scope-unique` | `idempotency.Request.Scope` is a constant, unique in the repository | error | registry | types | idempotency | experimental |
| `inbox/consumer-unique` | `inbox.Within`/`JoinTx`/`Middleware` consumer names are constants, unique in the repository | error | registry | types | inbox | experimental |
| `message/publisher-placement` | business code uses `message.Publisher` in `infrastructure/publication` and `infrastructure/*_acl.go` | error | symbol | types | messaging | experimental |
| `task/kind-unique-and-periodic` | `task.Definition.Kind` is unique and matches `<ctx>.<name>.v<N>`; `NewPeriodic` gets a task with a fresh ID per run and its schedule alone, free of `WithProcessAt`, `WithDeadline` and `WithID` | error | registry | types | tasks | experimental |
| `task/no-exec-info-in-domain` | `task.ExecutionInfoFromContext` feeds diagnostics in `transport/taskhandler` and `internal/pkg`; business decisions take their inputs from the task payload | error | symbol | types | tasks | experimental |
| `async/middleware-order` | in `task.Chain`/`message.Chain`, `Logging` and `Observing` wrap `Recover` | error | custom | types | messaging or tasks | planned |
| `retry/predicate-safety` | `retry.Do`/`DoValue` get `WithIf` or `WithErrors`; never retry `transaction.ErrOutcomeUnknown` or with an always-true predicate | error | custom | types | retry | planned |
| `fsm/contract-rules` | state machines are frozen with `fsm.MustFreeze` in package variables; labels are `<agg>.<state>`; no transitions defined in infrastructure | error | custom | types | fsm | planned |
| `lifecycle/last-in-fx-options` | the entry's `Lifecycle` module comes after every capability and context module | error | custom | syntax | always | planned |
| `lifecycle/no-go-or-init-in-business` | `internal/business` runs background work as runtimes contributed through `pkg.Contribute` and sets up state in constructors, free of `go` statements and `init()`; `Runtime.Name` values are unique | error | registry | types | always | experimental |
| `xorm/quoted-column-tag` | `xorm` tags are `-`, `'col'` or `'col' pk` | error | tag | syntax | xorm | experimental |
| `xorm/do-has-table-name` | structs with `xorm` tags live in infrastructure or `internal/pkg` and implement `TableName() string` | error | tag | types | xorm | experimental |

## DDD model, placement and wiring

| ID | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|
| `wiring/context-module-shape` | each context has `<ctx>.go` exposing `fx.Module("business.<ctx>", ...)`, and `application.go` when it has `application/` | error | custom | syntax | always | planned |
| `wiring/handlers-bound-in-module` | every eventhandler, messagehandler, taskhandler and connectrpc handler reaches its registration function (`Register*Handler`, `Bind`) through `fx.Invoke` in `<context>.go`; `fx.Provide` alone does not count | error | custom | types | always | planned |
| `ddd/handler-single-delegation` | each transport and eventhandler method calls at most one Application or Query method | error | custom | ssa | always | planned |
| `ddd/uuid-v7-only` | new IDs come from `uuid.NewV7()`, written `uuid.Must(uuid.NewV7())`, in place of `uuid.New()` or `NewString()` | error | symbol | types | always | experimental |
| `ddd/no-infra-tags-in-domain` | domain structs carry domain tags such as `validate`; persistence, config and wire tags (`xorm`, `db`, `gorm`, `sql`, `yaml`, `toml`, `protobuf`) live on infrastructure and contract types; `json` tags mark Domain Events | error | tag | types | always | experimental |
| `ddd/no-validate-tags-outside-domain` | `validate:"..."` tags state business invariants on domain types | error | tag | syntax | always | experimental |
| `ddd/aggregate-mutate-via-methods` | outside domain, no assignment, index assignment or address-of on domain type fields | error | custom | types | always | planned |
| `ddd/no-literal-aggregate-new` | domain struct literals only in domain, `infrastructure/convert.go` and `application/assembler.go`; restored values call `Validate()`; new ones use domain factories | error | custom | types | always | planned |
| `ddd/pure-mapping` | `convert.go` and `assembler.go` hold no Repository or Transactor and do no I/O | error | custom | types | always | planned |
| `ddd/no-stale-aggregate-reuse` | after `repo.Save(ctx, agg)`, no further mutation or second `Save` of that aggregate in the function | error | custom | ssa | always | planned |
| `ddd/cqrs-query-read-only` | `application/query` reads through its own query repository; Transactor, Dispatcher, idempotency Guard and domain Repositories belong to use cases | error | symbol | types | always | experimental |
| `ddd/transport-thin-adapter` | transport calls application use cases and queries, which own domain Repositories and the Transactor | error | symbol | types | always | experimental |
| `ddd/port-no-lifecycle-methods` | domain and application ports have no `Start`, `Close` or `Shutdown` | error | custom | types | always | planned |
| `ddd/outcome-unknown-before-cancel` | connectrpc error mapping matches `transaction.ErrOutcomeUnknown` before `context.Canceled`/`DeadlineExceeded` | error | custom | types | transaction | planned |
| `ddd/convert-copy-mutable-fields` | `convert.go` copies `[]byte`, slices and maps | warning | custom | types | always | planned |
| `ddd/interface-compile-assertion` | infrastructure adapters and connectrpc handlers assert `var _ Port = (*impl)(nil)` and `New*` returns the interface | warning | custom | syntax | always | planned |
| `ddd/no-wrapper-for-adopted-contracts` | no local interface that only restates `Transactor`, `message.Publisher` or `task.Enqueuer` | warning | custom | types | always | planned |

## Errors, logging, observability and security

| ID | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|
| `err/oops-no-double-wrap` | errors returned by the module's own functions are not `oops.Wrap`ped again; external errors are wrapped where first taken over | warning | custom | ssa | always | planned |
| `log/no-pii-in-logs-or-oops` | `slog`, logger and `oops.With` keys name no secret or PII fields (`password`, `token`, `dsn`, `authorization`, `email`, ...) | error | custom | syntax | always | planned |
| `log/use-ctx-and-logging-error` | services log through `log/slog`; with a ctx in scope they use the `*Context` or `LogAttrs` forms; errors go through `logging.Error(err)`; keys are snake_case | error | symbol | types | always | experimental |
| `log/no-log-and-return-or-silent-drop` | functions returning an error do not also log it; best-effort handlers that swallow an error log it | warning | custom | ssa | always | planned |
| `obs/no-manual-span-in-business` | domain, application and transport import no `go.opentelemetry.io/otel/*` | error | import | syntax | always | planned |
| `runtime/connect-server-hardening` | `http.Server` sets `ReadHeaderTimeout`, `IdleTimeout`, `MaxHeaderBytes`; `otelconnect` wraps the logging carrier interceptor | error | custom | types | always | planned |
| `runtime/no-log-full-option` | the entry never logs the whole `Option` struct | error | custom | types | always | planned |

## Cross-file consistency

| ID | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|
| `schema/layout-and-owner` | every `CREATE TABLE` in `migrations/<db>/schema.sql` has a valid `-- Owner:`; patches carry `Intent`, `Compatibility`, `Reversal` | error | artifact | artifacts | schema | experimental |
| `schema/table-owner-exclusive` | `TableName()` maps only tables the context owns; table names found in constant SQL outside the owner warn (heuristic) | error | artifact | artifacts | schema | experimental |
| `schema/mysql-storage-and-collation` | InnoDB, utf8mb4 and `utf8mb4_unicode_ci` for business tables; store tables match the contrib store (the check accepts `utf8mb4_0900_bin` on any table) | error | integration test | real MySQL | MySQL | stable |
| `schema/naming-and-comments` | lower snake_case singular table names, `uniq_`/`idx_` indexes, comments on every table and column | error | artifact | artifacts | schema | experimental |
| `schema/prohibited-types-and-ddl` | MySQL schemas use exact types and plain tables: the keyword precheck flags `FLOAT`, `DOUBLE`, `ENUM`, `SET`, `TIMESTAMP`, `DATETIME`, `FOREIGN KEY`, `TRIGGER`, `PROCEDURE`, `FUNCTION`, `VIEW`, `EVENT`; column types are confirmed by the integration test | error | artifact | artifacts | MySQL | experimental |
| `schema/columns-by-table-role` | standard columns (`id`, `version`, `created_at`, `updated_at`, optional `deleted_at`) on aggregate tables; projections opt out with `-- Role: projection` | error | artifact | artifacts | schema | experimental |
| `schema/index-caps` | at most 16 indexes per table, 5 columns per index, 3072-byte keys (InnoDB itself refuses longer keys) | error | integration test | real MySQL | MySQL | stable |
| `schema/do-ddl-and-capability-sync` | DO columns match the owning table; each enabled store capability has its tables | error | artifact | artifacts | schema | experimental |
| `sql/no-orm-autosync` | the schema comes from `migrations/<db>/schema.sql` and its patches; xorm `Sync`, `Sync2`, `SyncWithOptions`, `CreateTables` and `CreateTable` serve tests and test support packages | error | symbol | types | xorm | experimental |
| `sql/query-shape` | SQL literals avoid `SELECT *`, column-less `INSERT`, `UPDATE`/`DELETE ... JOIN` or `LIMIT`, and leading-wildcard `LIKE` | warning | custom | syntax | schema | planned |
| `config/capability-and-topics-sync` | `Option` fields, enabled modules and `defaults.yml` sections agree and implement `Validate() error`; `message.Bind` kinds match `kafka.topics` | error | artifact | artifacts | always | experimental |
| `config/timeout-budgets` | `max-poll-records × handler-timeout < 60s`, `idempotency.retention >= lease`, `outbox.max-backoff >= min-backoff`; deployment manifests are out of scope | error | artifact | artifacts | outbox or idempotency or messaging | experimental |
| `proto/layout-and-no-internal` | local contracts live under `proto/<ctx>/{private,public,integration,task}/v<N>` with `go_package` under `<module>/gen`; `gen/` holds only generated code | error | artifact | artifacts | local contracts | experimental |
| `contract/breaking` | `buf breaking` against the merge-base for local public, integration and task contracts (with `#subdir` when the module sits below the git root); `jimu.lint.json` rejects entries for it | error | buf | artifacts | local contracts | experimental |
| `proto/public-no-secret-fields` | public contracts expose what callers may see; `password`, `secret` and `token` fields belong to private contracts | warning | artifact | artifacts | local contracts | experimental |

## Dependency health

| ID | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|
| `health/retracted-deps` | go-jimu modules and jimu stay at versions their authors stand behind: a `[critical]` retraction fails every full run, other retractions fail changes to `go.mod` and warn otherwise; `Deprecated` warns | error | network | network | always | experimental |

## Hygiene

| ID | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|
| `hygiene/readme-pointers` | comments citing `"<Heading>" in README.md` point at a real heading | error | artifact | artifacts | always | experimental |

## Superseded

| ID | Replaced by |
|---|---|
| `hygiene/ignore-requires-reason` | The exemption file `jimu.lint.json` requires a reason on every entry; inline `//jimu:ignore` is not supported. |
| `proto/breaking-compat` | `contract/breaking`, so the group that cannot be exempted is one prefix. |

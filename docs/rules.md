# Rules

The catalog of `jimu lint` rules. IDs are `group/name` and are a public
contract once released: never removed; a renamed rule keeps its old ID as
an alias (`Rule.Aliases`), which `--rules`, `explain` and `jimu.lint.json`
still accept with a notice naming the current ID. Until v0.1.0, the first
release with lint, IDs change freely; the rules removed before it are listed
at the end.

Columns:

- **Kind**: `design`, `contract` or `style` (see
  [principles.md](principles.md#rule-kinds)). A design rule's diagnostic
  leads to a design change and its reason is an `explain` section; a
  contract rule's diagnostic names the runtime consequence and points to the
  component's go doc; a style rule's diagnostic names the convention and its
  reason, explained in the `style` document.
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
- **Status**: `implemented` or `planned`.

Rules whose mechanism is `integration test` are tests in the skeleton
(`internal/pkg/database/mysqltest`, run by `make integration`) rather than
`jimu lint` checks. A service owns them from `new` on and a jimu upgrade
does not change them.

The registry in `internal/rules` is the source for the `jimu lint` rules: a
test fails when a registered rule's row here differs from its metadata
(Kind, Checks, Severity, Mechanism, Cost, When, Status), or when a lint
rule's row that is not `planned` has no registered rule. Update the row in
the same change as the rule.

## arch: architecture and dependency boundaries

| ID | Kind | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|---|
| `arch/context-isolation` | design | `internal/business/<A>` reaches `<B>` through `<B>`'s published contracts; `<B>`'s packages and task contract stay inside `<B>` | error | import | syntax | always | implemented |
| `arch/layer-direction` | design | dependencies point inward: domain imports its own domain; application imports domain; transport imports application, domain and `internal/pkg`; infrastructure imports domain, application and `internal/pkg` | error | import | syntax | always | implemented |
| `arch/domain-denylist` | design | domain imports its own packages, value and algorithm libraries, and components `event`, `fsm`, `validation`; contracts, `go-jimu/contrib`, `internal/pkg`, components runtime packages, `database/sql`, `net/http`, `log`, `log/slog` and RPC, ORM, broker, DI or OTel SDKs belong to outer layers | error | import | syntax | always | implemented |
| `arch/core-no-contrib-or-sdk` | design | application and transport depend on components contracts, leaving `go-jimu/contrib` and storage, messaging or task drivers to infrastructure and `internal/pkg`; application leaves `net/http`, `components/message` (except `message/inbox`) and `event/outbox/publish` to infrastructure | error | import | syntax | always | implemented |
| `arch/provider-placement` | design | each library kind sits in the layers that adapt it: storage and cache clients (xorm, pgx, mysql, redis) in infrastructure and `internal/pkg`; connect servers in transport, clients in infrastructure, interceptors and server composition in `internal/pkg`, handler registration in the context root package; fx in the context root package, `internal/pkg` and `cmd`; kafka/franz-go and asynq, which components abstracts, in `internal/pkg` only; database drivers in `internal/pkg/database` | error | import | syntax | always | implemented |
| `arch/contract-visibility` | design | private and public contracts in the owner's transport and root package and in other contexts' infrastructure; integration contracts in the owner's infrastructure and in other contexts' transport and infrastructure; task contracts in the owner's application and transport; external contracts named outside `<ctx>.<audience>.v<N>` in transport, infrastructure and the root package; `cmd` uses any contract | error | import | syntax | always | implemented |
| `arch/entrypoint-and-pkg-isolation` | design | `cmd/*` imports context root packages and `internal/pkg`; `internal/pkg/*` serves every context and stays independent of business packages and contracts | error | import | syntax | always | implemented |
| `arch/pkg-runtime-modules` | design | each top-level package of `internal/pkg` is a runtime module: it exports a `Module` that an entry under `cmd` composes | error | custom | types | always | implemented |
| `arch/no-generic-package-names` | design | a context holds its root package and the layer packages `domain`, `application`, `infrastructure`, `transport`; packages below a layer carry the name of what they own rather than `common`, `shared`, `util`, `utils`, `helper`, `helpers`, `misc`, `models` | error | import | syntax | always | implemented |

## Transactions, events and async reliability

| ID | Kind | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|---|
| `tx/no-raw-db-in-business` | design | business code reaches the database through `*jimuxorm.DB` and `DB.Session(ctx)`; `*xorm.Engine`, `*sql.DB` and `*pgxpool.Pool` stay in `internal/pkg/database` | error | symbol | types | transaction | implemented |
| `tx/app-transactor-only` | design | application opens transactions through the `transaction.Transactor` port the module provides with `*transaction.Manager`; transport and domain use only the `transaction` package's error values, such as `ErrConflict` and `ErrOutcomeUnknown` | error | symbol | types | transaction | implemented |
| `tx/no-nested-within` | design | a use case opens one `Within`/`DoWithin`; work that commits on its own runs under `transaction.Detach(ctx)` | error | tx | ssa | transaction | implemented |
| `tx/single-aggregate-per-within` | design | each `Within` saves one aggregate: one Repository `Save` per transaction | error | tx | ssa | transaction | implemented |
| `tx/no-background-ctx-in-within` | design | inside a transaction callback, repositories and dispatchers get the callback's ctx | error | tx | ssa | transaction | implemented |
| `tx/no-external-io-in-within` | design | `Within`/`DoWithin` callbacks hold database writes; `Publish`, `Enqueue`, generated RPC clients and `http.Client` run before the transaction or after commit | error | tx | ssa | transaction | implemented |
| `outbox/dispatch-inside-tx` | design | `Save` and `DispatchAll` share one `Within`/`DoWithin` | error | tx | ssa | outbox | implemented |
| `outbox/publish-pure-translation` | design | `publish.Bind` translators read the event alone, leaving `time.Now()` out, and set `OccurredAt` and `Payload` | error | custom | types | outbox | implemented |
| `outbox/markdone-tail` | design | `outbox.MarkDone(ctx)` is the last step inside the transaction callback | warning | tx | ssa | outbox | implemented |
| `outbox/event-json-tags` | contract | exported fields of domain types implementing `event.Event` carry explicit snake_case `json` tags | error | tag | types | always | implemented |
| `outbox/event-validate-receiver` | contract | value-type events implementing `Validate() error` use a value receiver | error | custom | types | event | implemented |
| `outbox/handler-name-unique` | contract | `outbox.Bind`, `outbox.NewHandler` and `publish.Bind` handler names are constants, unique in the repository | error | registry | types | outbox | implemented |
| `idempotency/snapshot-json-tags` | contract | exported fields of `DoWithin[Res]`/`Do[Res]` results carry explicit `json` tags | error | tag | types | idempotency | implemented |
| `idempotency/fingerprint-no-secret` | contract | `idempotency.Fingerprint` arguments carry request fields other than secrets (`Password`, `Secret`, `Token`, `Credential`) | error | custom | types | idempotency | implemented |
| `idempotency/scope-unique` | contract | `idempotency.Request.Scope` is a constant, unique in the repository | error | registry | types | idempotency | implemented |
| `inbox/consumer-unique` | contract | `inbox.Within`/`JoinTx`/`Middleware` consumer names are constants, unique in the repository | error | registry | types | inbox | implemented |
| `message/publisher-placement` | design | business code uses `message.Publisher` in infrastructure | error | symbol | types | messaging | implemented |
| `task/kind-unique-and-periodic` | contract | `task.Definition.Kind` is unique and reads `<ctx>.<segments>.v<N>`, starting with the owning context and ending with the payload version; `NewPeriodic` gets a task with a fresh ID per run and its schedule alone, free of `WithProcessAt`, `WithDeadline` and `WithID` | error | registry | types | tasks | implemented |
| `task/no-exec-info-in-domain` | design | `task.ExecutionInfoFromContext` feeds diagnostics in transport and `internal/pkg`; business decisions take their inputs from the task payload | error | symbol | types | tasks | implemented |
| `async/middleware-order` | contract | in `task.Chain`/`message.Chain`, `Logging` and `Observing` wrap `Recover` | error | custom | types | messaging or tasks | implemented |
| `retry/predicate-safety` | contract | `retry.Do`/`DoValue` get `WithIf` or `WithErrors` naming the transient errors; `transaction.ErrOutcomeUnknown` and always-true predicates stay out | error | custom | types | retry | implemented |
| `fsm/contract-rules` | design | state machines are frozen with `fsm.MustFreeze` in package variables; labels are `<agg>.<state>`; transitions are defined outside infrastructure | error | custom | types | fsm | implemented |

## Runtime and wiring

| ID | Kind | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|---|
| `lifecycle/last-in-fx-options` | contract | the entry's `Lifecycle` module comes after every capability and context module | error | custom | syntax | always | implemented |
| `lifecycle/runtime-name-unique` | contract | `Runtime.Name` values passed to `pkg.Contribute` are constants, unique in the repository | error | registry | types | always | implemented |
| `lifecycle/no-init` | style | hand-written packages set up state in constructors that fx provides and register through their `Module`, leaving `init()` to generated code | error | custom | syntax | always | implemented |
| `wiring/context-module-shape` | design | each context's root package exposes one `fx.Module("business.<ctx>", ...)` | error | custom | syntax | always | implemented |
| `wiring/handlers-bound-in-module` | design | every handler type the context provides, recognised by the registration interface it implements (connect handler, `event.Handler`, message and task handlers), reaches its registration function (`Register*Handler`, `Bind`, `Subscribe`) through `fx.Invoke` in the context root package; `fx.Provide` alone leaves it unbound | error | custom | types | always | implemented |

## DDD model and placement

| ID | Kind | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|---|
| `ddd/handler-single-delegation` | design | each transport method and event handler calls at most one Application or Query method; calls on a value that use case returned, such as a subscription's `Next` and `Close`, belong to that one call | error | custom | ssa | always | implemented |
| `ddd/no-infra-tags-in-domain` | design | domain structs carry domain tags such as `validate`; persistence, config and wire tags (`xorm`, `db`, `gorm`, `sql`, `yaml`, `toml`, `protobuf`) live on infrastructure and contract types; `json` tags mark Domain Events | error | tag | types | always | implemented |
| `ddd/no-validate-tags-outside-domain` | design | in `internal/business`, `validate:"..."` tags state business invariants on domain types; transport input states wire checks in its contract | error | tag | syntax | always | implemented |
| `ddd/change-through-methods` | design | outside domain and infrastructure, domain types with invariants (a `NewXxx` factory or a `Validate()` method) change through their methods: assignment, index assignment and address-of on their fields stay in domain; test support packages (`*test`) are exempt | error | custom | types | always | implemented |
| `ddd/create-through-factory` | design | application and transport create domain types with invariants through their factory, leaving struct literals and conversions such as `domain.Email(s)` to domain; infrastructure restores persisted state with literals and returns the value after `Validate()` passes; test support packages (`*test`) are exempt | error | custom | types | always | implemented |
| `ddd/pure-mapping` | design | a mapping (a function whose inputs, receiver included, are only values of one representation, a domain type or a DTO or data object, and whose result is the other, plus an optional error) maps values only: Repositories, Transactors and I/O live in its callers; application maps aggregates to DTOs in that direction only, and creates domain values from its inputs through their factories; test support packages (`*test`) are exempt | error | custom | types | always | implemented |
| `ddd/convert-copy-mutable-fields` | design | a mapping between a domain type and a data object (as `ddd/pure-mapping` defines it) copies `[]byte`, slices and maps | warning | custom | types | always | implemented |
| `ddd/no-stale-aggregate-reuse` | design | a function saves an aggregate after its last change: once `repo.Save(ctx, agg)` runs, `agg` is only read, assembled or drained | error | custom | ssa | always | implemented |
| `ddd/cqrs-query-read-only` | design | `application/query` reads through its own query repository; Transactor, Dispatcher, idempotency Guard and domain Repositories belong to use cases | error | symbol | types | always | implemented |
| `ddd/transport-thin-adapter` | design | transport calls application use cases and queries, which own domain Repositories and the Transactor | error | symbol | types | always | implemented |
| `ddd/port-no-lifecycle-methods` | design | domain and application ports name business capabilities; `Start`, `Close` and `Shutdown` belong to the runtime in `internal/pkg`; a handle a port method returns, such as a subscription, may have `Close` | error | custom | types | always | implemented |
| `ddd/outcome-unknown-before-cancel` | design | transport error mapping matches `transaction.ErrOutcomeUnknown` before `context.Canceled`/`DeadlineExceeded` | error | custom | types | transaction | implemented |
| `ddd/no-wrapper-for-adopted-contracts` | design | code depends on `transaction.Transactor`, `message.Publisher` and `task.Enqueuer` directly rather than on a local interface restating them | warning | custom | types | always | implemented |
| `ddd/one-port-per-authority` | design | a context reaches each authority, the contract or client module its Port adapters depend on, through one Port per layer (domain, application) named after the channel; adapters reaching only `net/http` stay out of scope | warning | custom | types | always | implemented |

## Errors and logging

| ID | Kind | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|---|
| `err/oops-at-origin` | style | an error becomes an `oops` error once, where it starts: an error a library outside the module and go-jimu creates (`errors.New`, `fmt.Errorf` without `%w`, `ctx.Err()`, a decoder's error) is wrapped where the module first takes it over; errors returned by the module's own functions and go-jimu components, and errors combined with `fmt.Errorf` `%w` or `errors.Join`, pass up unchanged; test support packages are exempt | warning | custom | ssa | always | implemented |
| `log/no-pii-in-logs-or-oops` | style | `slog`, logger and `oops.With` keys name identifiers and outcomes, leaving secrets and PII (`password`, `token`, `dsn`, `authorization`, `email`, ...) out | error | custom | syntax | always | implemented |
| `log/use-ctx-and-logging-error` | style | services log through `log/slog`; with a ctx in scope they use the `*Context` or `LogAttrs` forms; errors go through `logging.Error(err)`; keys are snake_case | error | symbol | types | always | implemented |
| `log/no-log-and-return-or-silent-drop` | style | a function returning an error leaves logging to its caller; best-effort handlers that swallow an error log it | warning | custom | ssa | always | implemented |

## Persistence, schema and configuration

| ID | Kind | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|---|
| `schema/table-owner` | design | every `CREATE TABLE` in `migrations/<db>/schema.sql` names one owning context or runtime package with `-- Owner:` | error | artifact | artifacts | schema | implemented |
| `schema/table-owner-exclusive` | design | `TableName()` maps only tables the context owns; table names found in constant SQL outside the owner warn (heuristic) | error | artifact | artifacts | schema | implemented |
| `schema/columns-by-table-role` | design | standard columns (`id`, `version`, `created_at`, `updated_at`, optional `deleted_at`) on aggregate tables; projections opt out with `-- Role: projection` | error | artifact | artifacts | schema | implemented |
| `schema/patch-header` | style | every patch in `migrations/<db>/patches/` starts with `Intent`, `Compatibility` and `Reversal` comments | error | artifact | artifacts | schema | implemented |
| `schema/prohibited-types-and-ddl` | style | MySQL schemas use exact types and plain tables: the keyword precheck flags `FLOAT`, `DOUBLE`, `ENUM`, `SET`, `TIMESTAMP`, `DATETIME`, `FOREIGN KEY`, `TRIGGER`, `PROCEDURE`, `FUNCTION`, `VIEW`, `EVENT`; column types are confirmed by the integration test | error | artifact | artifacts | MySQL | implemented |
| `schema/do-ddl-and-capability-sync` | contract | DO columns match the owning table; each enabled store capability has its tables | error | artifact | artifacts | schema | implemented |
| `schema/mysql-storage-and-collation` | contract | InnoDB, utf8mb4 and `utf8mb4_unicode_ci` for business tables; store tables match the contrib store (the check accepts `utf8mb4_0900_bin` on any table) | error | integration test | real MySQL | MySQL | implemented |
| `schema/index-caps` | contract | at most 16 indexes per table, 5 columns per index, 3072-byte keys (InnoDB itself refuses longer keys) | error | integration test | real MySQL | MySQL | implemented |
| `xorm/do-has-table-name` | design | structs xorm reads and writes as table rows (`Insert`, `Update`, `Get` by key) live in infrastructure or `internal/pkg` and implement `TableName() string`; query result shapes are free of it | error | tag | types | xorm | implemented |
| `sql/no-orm-autosync` | contract | the schema comes from `migrations/<db>/schema.sql` and its patches; xorm `Sync`, `Sync2`, `SyncWithOptions`, `CreateTables` and `CreateTable` serve tests and test support packages | error | symbol | types | xorm | implemented |
| `config/capability-and-topics-sync` | contract | `Option` fields, enabled modules and `defaults.yml` sections agree and implement `Validate() error`; `message.Bind` kinds match `kafka.topics` | error | artifact | artifacts | always | implemented |
| `config/timeout-budgets` | contract | `max-poll-records × handler-timeout < 60s`, `idempotency.retention >= lease`, `outbox.max-backoff >= min-backoff`; deployment manifests are out of scope | error | artifact | artifacts | outbox or idempotency or messaging | implemented |

## Contracts

| ID | Kind | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|---|
| `proto/layout-and-no-internal` | design | local contracts live under `proto/<ctx>/{private,public,integration,task}/v<N>` with `go_package` under the generated-code root `buf.gen.yaml` names, followed by `<ctx>/<audience>/v<N>`; that root holds only generated code | error | artifact | artifacts | local contracts | implemented |
| `contract/breaking` | design | `buf breaking` against the merge-base for local public, integration and task contracts (with `#subdir` when the module sits below the git root); `jimu.lint.json` rejects entries for it | error | buf | artifacts | local contracts | implemented |
| `proto/public-no-secret-fields` | design | public contracts expose what callers may see; `password`, `secret` and `token` fields belong to private contracts, except a credential a response issues to its own caller | warning | artifact | artifacts | local contracts | implemented |

## Dependency health and hygiene

| ID | Kind | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|---|
| `health/components-v1` | contract | `go.mod` requires `github.com/go-jimu/components` v1, the package layout the rules read; on an older major, every rule and rule clause keyed on component package paths (capabilities, dependency categories, known symbols) stays inactive | error | artifact | artifacts | always | implemented |
| `health/retracted-deps` | contract | go-jimu modules and jimu stay at versions their authors stand behind: a retraction whose rationale starts with `[critical]` fails every full run, other retractions fail changes to `go.mod` and warn otherwise; `Deprecated` warns | error | network | network | always | implemented |
| `hygiene/readme-pointers` | style | comments citing `"<Heading>" in README.md` point at a real heading | error | artifact | artifacts | always | implemented |

## Planned

| ID | Kind | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|---|
| `obs/no-manual-span-in-business` | design | domain, application and transport leave tracing to the runtime: `go.opentelemetry.io/otel/*` is imported in infrastructure and `internal/pkg` | error | import | syntax | always | planned |

## Removed before release

| ID | Where it went |
|---|---|
| `lifecycle/no-go-or-init-in-business` | Split: `lifecycle/no-init` and `lifecycle/runtime-name-unique`; how code uses goroutines is out of scope. |
| `schema/layout-and-owner` | Split: `schema/table-owner` and `schema/patch-header`. |
| `ddd/aggregate-mutate-via-methods` | `ddd/change-through-methods`, covering every domain type with invariants. |
| `ddd/no-literal-aggregate-new` | `ddd/create-through-factory`, covering every domain type with invariants. |
| `err/oops-no-double-wrap` | `err/oops-at-origin`, which also checks where an external error is first wrapped. |
| `ddd/interface-compile-assertion` | Dropped: returning interfaces from constructors runs against Go practice, and fx injection already checks that an adapter implements its Port. |
| `ddd/uuid-v7-only` | The skeleton's `.golangci.yml` (`forbidigo`). |
| `arch/forbidden-deps` | The skeleton's `.golangci.yml` (`depguard`). |
| `test/no-prod-import-test-pkgs` | The skeleton's `.golangci.yml` (`depguard`). |
| `runtime/connect-server-hardening` | The skeleton's `.golangci.yml` (`gosec`) for `http.Server` timeouts; the interceptor order is the generated code. |
| `runtime/no-log-full-option` | Dropped: a service decides how its entry logs its options. |
| `xorm/quoted-column-tag` | Dropped: general style, not a go-jimu convention. |
| `sql/query-shape` | Dropped: general SQL style. |
| `schema/naming-and-comments` | Dropped: general schema style. |
| `hygiene/ignore-requires-reason` | The exemption file `jimu.lint.json` requires a reason on every entry; inline `//jimu:ignore` is not supported. |
| `proto/breaking-compat` | `contract/breaking`, so the group that cannot be exempted is one prefix. |

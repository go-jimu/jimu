# Rules

The catalog of `jimu lint` rules. IDs are `group/name`; a renamed rule's
old ID is recorded in the `CHANGELOG.md` (see
[principles.md](principles.md#rule-lifecycle)).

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
- **When**: `always`, or what activates the rule: one of the capabilities
  joined by "or", and every one after "and". `MySQL` and `PostgreSQL` are
  the service's database (see [The database](#the-database)), `schema` a
  `migrations/<db>/schema.sql`.
- **Status**: `implemented` or `planned`.

Rules whose mechanism is `integration test` are tests in the skeleton
(`internal/pkg/runtime/database/mysqltest` on MySQL, `postgrestest` on PostgreSQL,
run by `make integration`) rather than `jimu lint` checks. A service owns
them from `new` on and a jimu upgrade does not change them.

## The database

A service has one transactional database, MySQL or PostgreSQL: the one its
contrib transaction adapter runs on, else the one `migrations/<db>/` is named
after (see [principles.md](principles.md#service-layout), The database).
Rules about the model hold on both. Rules that read what xorm or MySQL
declare apply there alone:

| Rule | Without xorm (`database/sql` / `pgx`) or on PostgreSQL |
|---|---|
| `xorm/do-has-table-name` | does not apply without xorm: `database/sql` and `pgx` read no table name from a Data Object |
| `schema/table-owner-exclusive` | does not apply without xorm: it reads `TableName()`; `schema/sql-cross-owner` holds table ownership |
| `schema/mysql-storage-and-collation` | MySQL alone; `schema/postgresql-storage` holds what PostgreSQL has in its place |
| `schema/do-ddl-and-capability-sync` | without xorm, the Data Object columns do not apply; the contrib stores' tables do |
| `sql/no-orm-autosync` | without xorm, the xorm calls do not apply; the contrib stores' `CreateTable` does |
| `schema/prohibited-types-and-ddl` | applies with the database's type names |
| every other rule | applies on both databases |

A full run on a service that has a database and no
`migrations/<db>/schema.sql` warns on stderr, naming the rules that did not
run.

The registry in `internal/rules` is the source for the `jimu lint` rules: a
test fails when a registered rule's row here differs from its metadata
(Kind, Checks, Severity, Mechanism, Cost, When, Status), or when a lint
rule's row that is not `planned` has no registered rule. Update the row in
the same change as the rule.

## arch: architecture and dependency boundaries

| ID | Kind | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|---|
| `arch/context-isolation` | design | `internal/business/<A>` reaches `<B>` through `<B>`'s published contracts; `<B>`'s packages and task contract stay inside `<B>` | error | import | syntax | always | implemented |
| `arch/layer-direction` | design | dependencies point inward: domain imports its own domain; application imports domain; transport and infrastructure import them and also `internal/pkg/runtime` and `internal/pkg/clients`; every layer imports the other packages of `internal/pkg` (`arch/pkg-shared` holds a layer to what they import); of the module's own packages, a context's layers and its root package import the context, `internal/pkg` and contracts alone, and its infrastructure and transport also a package outside the service's homes, which `arch/program-boundary` holds to the wire contract of another program (`arch/domain-denylist` reports domain); a test support package (`*test`) in application imports the test support packages of `internal/pkg/runtime` too; `arch/no-generic-package-names` reports a context package beside the layers once, at its package clause | error | import | syntax | always | implemented |
| `arch/domain-denylist` | design | domain imports its own packages, the shared components of `internal/pkg`, value and algorithm libraries, and components `event`, `fsm`, `validation`; contracts, `go-jimu/contrib`, `internal/pkg/runtime`, `internal/pkg/clients`, components runtime packages, `database/sql`, `net/http`, `log`, `log/slog` and RPC, ORM, broker, DI or OTel SDKs belong to outer layers; a file that uses the values alone of `net/http` (`Header`, `Cookie`, `Request`, `Response`, the status and method constants) or of `log/slog` (`Value`, `Attr`, `LogValuer` and their constructors) is free; a test support package (`*test`) in domain imports the test support packages of `internal/pkg/runtime`; `arch/context-isolation` reports another context's task contract | error | import | types | always | implemented |
| `arch/core-no-contrib-or-sdk` | design | application and transport depend on components contracts: `go-jimu/contrib`, `database/sql`, database, cache and broker clients belong to infrastructure and `internal/pkg/runtime`, and Kafka and asynq clients (`contrib/message/kafka` and `contrib/task/asynq` included) to `internal/pkg/runtime` alone (`arch/provider-placement`, which also reports a database driver's blank import); application leaves `net/http`, apart from its values (`arch/domain-denylist` lists them), `components/message` (except `message/inbox`) and `event/outbox/publish` to infrastructure | error | import | types | always | implemented |
| `arch/provider-placement` | design | each library kind sits in the layers that adapt it: storage, SQL builder and cache clients (xorm, pgx, mysql, go-sqlbuilder, otelsql, redis) in infrastructure and `internal/pkg/runtime`; application reaches connect APIs through transport handlers and infrastructure Port adapters; fx in the context root package, `internal/pkg/runtime` and `cmd` (`arch/pkg-shared` reports it in the rest of `internal/pkg`); Kafka and asynq clients (`contrib/message/kafka` and `contrib/task/asynq` included), which components abstracts, in `internal/pkg/runtime` only; database drivers in `internal/pkg/runtime/database`; test support packages (`*test`) are exempt | error | import | syntax | always | implemented |
| `arch/contract-visibility` | design | private and public contracts in the owner's transport and root package and in other contexts' infrastructure, and one of a context the service lacks, which another module defines, also in the transport and root package of the context that serves it; integration contracts in the owner's infrastructure and in other contexts' transport and infrastructure; task contracts in the owner's application and transport; external contracts named outside `<ctx>.<audience>.v<N>` in transport, infrastructure and the root package; `cmd` uses any contract | error | import | syntax | always | implemented |
| `arch/entrypoint-and-runtime-isolation` | design | `cmd/*` and every package outside the contexts import context root packages, leaving a context's layers to the context (`arch/program-boundary` holds a package outside the service's homes to its program); a test support package (`*test`) outside the contexts composes those layers as a `_test.go` file does; `cmd/*` imports `internal/pkg/runtime` too; `internal/pkg/runtime/*` serves every context and stays independent of business packages and of the contracts this module generates; it may use message contracts from other modules, such as an identity contract its issuer publishes, and an RPC contract from another module belongs to the context that serves or calls it | error | import | syntax | always | implemented |
| `arch/runtime-modules` | design | each top-level package of `internal/pkg/runtime` is a runtime module: it exports a `Module` that an entry under `cmd` composes, in its own package or in one it imports; `arch/no-generic-package-names` reports one with a generic name and without a `Module` | error | custom | types | always | implemented |
| `arch/pkg-shared` | design | `internal/pkg` holds the components the service reuses; outside `runtime` and `clients` a package of it imports its sibling packages and libraries, leaving the contexts, `internal/pkg/runtime`, `internal/pkg/clients`, `cmd`, contracts and fx to the packages that own them, and a `clients` package leaves fx to the runtime too. An interface it declares has its implementations beside it: a function of a runtime module, a client or a context's infrastructure or transport that returns one is reported, since a capability that needs a provider is a Port. A full run also looks through it: a context's layer that imports a shared component is held to the libraries that component imports, directly or through its siblings, by the layer's own import rules, and its exported types are held to names that every context's `domain` leaves free; a test support package (`*test`) is exempt | error | custom | types | always | implemented |
| `arch/clients-library` | design | `internal/pkg/clients/<system>` holds a client of another system that several contexts share: a library in that system's language, which imports libraries, shared components and other clients, and leaves the contexts, `internal/pkg/runtime`, `cmd`, the service's contracts and every package outside the service's homes to their owners; `arch/pkg-shared` reports fx there and `arch/provider-placement` a storage, cache, Kafka or task queue client; a test support package (`*test`) is exempt | error | import | syntax | always | implemented |
| `arch/clients-shared` | design | a client under `internal/pkg/clients` is imported by at least two contexts of a service that has several; one a single context imports is that context's adapter to the system and belongs in its `infrastructure` (heuristic: lint reads who imports the client, while who owns the relationship to the system is decided in the design, so a client whose second context is still to come is reported too) | warning | custom | types | always | implemented |
| `arch/program-boundary` | design | a module holds one service and may hold other programs: an entry under `cmd` that imports a context or `internal/pkg/runtime` is an entry of the service, and any other entry is another program. A package outside the contexts, `internal/pkg`, `cmd` and the generated code that an entry of the service runs is reported, unless another program runs it too and it imports what domain may, which makes it the wire contract the two share; a package another program runs imports libraries, shared components and clients, leaving the contexts and the runtime modules to the service; a package only tests reach and a test support package (`*test`) are free | error | custom | types | always | implemented |
| `arch/no-generic-package-names` | design | a context holds its root package and the layer packages `domain`, `application`, `infrastructure`, `transport`; packages below a layer carry the name of what they own rather than `common`, `shared`, `util`, `utils`, `helper`, `helpers`, `misc`, `models` | error | import | syntax | always | implemented |
| `arch/test-code-isolation` | design | test code stays out of the service's entries: a test support package (a package whose directory name ends in `test`, such as `ordertest`, `mysqltest` or `net/http/httptest`), `testing` and the test libraries (testify, `go.uber.org/mock`, `golang/mock`, go-sqlmock, miniredis, testcontainers-go, goleak) are imported by `_test.go` files and test support packages alone; the rules that exempt test support packages rest on this | error | import | syntax | always | implemented |

## Transactions, events and async reliability

| ID | Kind | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|---|
| `tx/no-raw-db-in-business` | contract | business code reaches the database through the `DB` of the contrib transaction adapter (`*jimumysql.DB`, `*jimupgx.DB` or `*jimuxorm.DB`) and `DB.Session(ctx)`; `*xorm.Engine`, `*sql.DB`, `*sql.Conn`, `*sql.Tx`, `sql.Open`, `sql.OpenDB`, `otelsql.Open`, `otelsql.OpenDB`, `*pgxpool.Pool`, `*pgx.Conn` and `pgx.Connect` stay in `internal/pkg/runtime/database` | error | symbol | types | transaction | implemented |
| `tx/app-transactor-only` | design | application opens transactions through the `transaction.Transactor` port the module provides with `*transaction.Manager`, which its test support packages (`*test`) may hold; transport uses only the `transaction` package's error values, such as `ErrConflict` and `ErrOutcomeUnknown`, and leaves a `Transactor` it holds to `ddd/transport-thin-adapter`; domain leaves `transaction` to application (`arch/domain-denylist`) | error | symbol | types | transaction | implemented |
| `tx/no-nested-within` | design | a use case opens one `Within`/`DoWithin`; work that commits on its own runs under `transaction.Detach(ctx)` | error | tx | ssa | transaction | implemented |
| `tx/single-aggregate-per-within` | design | each `Within` saves one aggregate: every execution path through the callback, same-package helpers included, runs at most one `Save` called on a Repository, and a `Save` in a loop, or in a helper called in a loop, counts as many | error | tx | ssa | transaction | implemented |
| `tx/no-background-ctx-in-within` | contract | inside a transaction callback, the same-package functions and func literals it calls included, repositories and dispatchers get the callback's ctx or a ctx derived from it; func literals handed to other functions lie outside the check | error | tx | ssa | transaction | implemented |
| `tx/no-external-io-in-within` | design | `Within`/`DoWithin` callbacks call Repositories, also through an interface that embeds one, transaction participants, which are `Dispatch` and `DispatchAll` (also as an interface method with the name and signature of `event.Dispatcher`'s), `outbox.MarkDone`, `inbox.JoinTx` (also behind an interface restating it) and idempotency, and domain code, Ports the context's `domain` package implements included, generic types among them; other Domain and Application Ports, named by the interface the call is made on, and `task.Enqueuer.Enqueue` run before the transaction or after commit | error | tx | ssa | transaction | implemented |
| `tx/outcome-unknown-before-cancel` | design | a transport function that matches both `transaction.ErrOutcomeUnknown` and `context.Canceled`/`DeadlineExceeded`, through `errors.Is`, `==` or a switch case, matches `ErrOutcomeUnknown` first | error | custom | types | transaction | implemented |
| `outbox/dispatch-inside-tx` | design | `Save` and `DispatchAll` share one `Within`/`DoWithin`, also opened through an interface restating `Transactor.Within`; an interface method with the name and signature of `event.Dispatcher`'s `Dispatch` or `DispatchAll` dispatches as they do; a func literal holding them that any other call runs is reported at that call, as a transaction that lies outside what the rules follow | error | tx | ssa | outbox | implemented |
| `outbox/publish-pure-translation` | design | `publish.Bind` translators read the event alone, leaving `time.Now()` out, and set `OccurredAt` and `Payload` | error | custom | types | outbox | implemented |
| `outbox/markdone-tail` | contract | `outbox.MarkDone(ctx)` runs inside a transaction callback, and the `Within`/`DoWithin` that holds it is the last effect of the function that opens it, such as the Event Handler's `Handle`: an effect is a transaction, a dispatch, or a call on a Repository, a Port, `message.Publisher` or `task.Enqueuer`, made directly or through same-package functions; a retry loop's next attempt, deferred calls and the function's callers lie outside the check | error | tx | ssa | outbox | implemented |
| `outbox/event-json-tags` | contract | exported fields of domain types implementing `event.Event`, and of their payload types (the struct types of the same domain package that their JSON-encoded fields reach through pointers, slices, arrays, maps, named and generic types and nested structs; a type with its own `MarshalJSON` or `MarshalText` shapes its JSON and ends the walk), carry explicit snake_case `json` tags | error | tag | types | always | implemented |
| `outbox/event-validate-receiver` | contract | value-type events implementing `Validate() error` use a value receiver | error | custom | types | event | implemented |
| `outbox/handler-name-unique` | contract | `outbox.Bind`, `outbox.NewHandler` and `publish.Bind` handler names are constants or zero-argument calls to a function whose body returns one, unique in the repository | error | registry | types | outbox | implemented |
| `idempotency/snapshot-json-tags` | contract | exported fields of `DoWithin[Res]`/`Do[Res]` results carry explicit `json` tags | error | tag | types | idempotency | implemented |
| `idempotency/fingerprint-no-secret` | contract | `idempotency.Fingerprint` arguments carry request fields other than secrets (`Password`, `Secret`, `Token`, `Credential`) | error | custom | types | idempotency | implemented |
| `idempotency/scope-unique` | contract | `idempotency.Request.Scope` is a constant or a zero-argument call to a function whose body returns one, unique in the repository | error | registry | types | idempotency | implemented |
| `inbox/consumer-unique` | contract | `inbox.Within`/`JoinTx`/`Middleware` consumer names are constants or zero-argument calls to a function whose body returns one, unique in the repository | error | registry | types | inbox | implemented |
| `message/publisher-placement` | design | business code uses `message.Publisher` in infrastructure, and the context's root package passes one to the bindings it wires; application and domain leave `components/message` to infrastructure (`arch/core-no-contrib-or-sdk`, `arch/domain-denylist`) | error | symbol | types | messaging | implemented |
| `task/kind-unique-and-periodic` | contract | `task.Definition.Kind` is unique and reads `<ctx>.<segments>.v<N>`, starting with the owning context and ending with the payload version; `NewPeriodic` gets a task with a fresh ID per run and its schedule alone, free of `WithProcessAt`, `WithDeadline` and `WithID` | error | registry | types | tasks | implemented |
| `task/no-exec-info-in-domain` | design | `task.ExecutionInfoFromContext` feeds diagnostics in transport and `internal/pkg/runtime`; business decisions take their inputs from the task payload; domain leaves `components/task` to application (`arch/domain-denylist`) | error | symbol | types | tasks | implemented |
| `async/middleware-order` | contract | in `task.Chain`, `task.ChainFunc`, `task.WithMiddleware` and `[]task.Middleware` literals, `Logging` and `Observing` come before `Recover`; the rule covers tasks alone, as the Kafka consumer recovers a Message Handler's panic itself | error | custom | types | tasks | implemented |
| `retry/predicate-safety` | contract | `retry.Do`/`DoValue` get `WithIf` or `WithErrors` naming the transient errors; `transaction.ErrOutcomeUnknown` and always-true predicates stay out | error | custom | types | retry | implemented |
| `fsm/must-freeze` | contract | state machines are frozen with `fsm.MustFreeze` once, as the package initialises, in package-level variables; a function literal's body runs later, on each call | error | custom | types | fsm | implemented |
| `fsm/state-label-format` | style | string constants that become an `fsm.StateLabel`, literals and untyped or `string` constants alike, read `<aggregate>.<state>` in lowercase snake_case, such as `order.paid` | error | custom | types | fsm | implemented |
| `fsm/transitions-outside-infra` | design | state machine transitions (`AddTransition`, `RegisterStateBuilder`) are defined outside infrastructure, next to the aggregate | error | custom | types | fsm | implemented |

## Runtime and wiring

| ID | Kind | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|---|
| `wiring/context-module-shape` | design | each context's root package exposes one `fx.Module("business.<ctx>", ...)` as its `Module`, which an entry under `cmd` composes, in its own package or in one it imports | error | custom | types | always | implemented |
| `wiring/handlers-bound-in-module` | design | every handler type the context provides, recognised by the registration interface it implements (connect handler, `event.Handler`, message and task handlers; a generated connect client is a client) or by an exported method a typed `Bind` takes (a context, then one `event.Event`, or a `message.Message` or `task.Task` with its payload), reaches its registration function (`Register*Handler`, `Bind`, `Subscribe`) through `fx.Invoke` in the context root package; `fx.Provide` alone leaves it unbound | error | custom | types | always | implemented |
| `wiring/lifecycle-last` | contract | the entry's `Lifecycle` module comes after every capability and context module | error | custom | syntax | always | implemented |
| `wiring/runtime-name-unique` | contract | `Runtime.Name` values passed to `runtime.Contribute` are constants or zero-argument calls to a function whose body returns one, unique in the repository | error | registry | types | always | implemented |
| `wiring/no-init` | style | hand-written packages set up state in constructors that fx provides and register through their `Module`, leaving `init()` to generated code | error | custom | syntax | always | implemented |

## DDD model and placement

| ID | Kind | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|---|
| `ddd/handler-single-delegation` | design | every execution path through a transport method or a handler method (one a registration interface declares or a typed `Bind` takes), the package's functions and the type's other methods it calls included, calls at most one use case, an exported Application or Query method taking `ctx` first, and a call in a loop counts as many; a func literal handed to other code is a handler of its own, and calls on a value that use case returned, such as a cursor's `Next(ctx)`, belong to that one call | error | custom | ssa | always | implemented |
| `ddd/no-infra-tags-in-domain` | design | domain structs carry domain tags such as `validate`; persistence, config and wire tags (`xorm`, `db`, `gorm`, `sql`, `yaml`, `toml`, `protobuf`) live on infrastructure and contract types; `json` tags mark Domain Events and their payload types (as `outbox/event-json-tags` defines them), and the types such a walk reaches through a type with its own `MarshalJSON` or `MarshalText`, whose tags may shape what it writes | error | tag | types | always | implemented |
| `ddd/validate-tags-in-domain-or-transport` | design | in `internal/business`, `validate:"..."` tags state business invariants on domain types and wire checks on transport types; application and infrastructure types carry plain fields | error | tag | syntax | always | implemented |
| `ddd/change-through-methods` | design | outside domain and infrastructure, domain types with invariants (a type with a factory, an exported function of its domain package returning it or a pointer to it, optionally with an error, whose parameters are all of other types, such as `NewOrder` or `ParseEmail`, or with a `Validate()` method) change through their methods: assignment, index assignment and address-of on their fields stay in domain; test support packages (`*test`) are exempt | error | custom | types | always | implemented |
| `ddd/create-through-factory` | design | application and transport create domain types with invariants (as `ddd/change-through-methods` defines them) through a factory, zero values included; struct literals (`T{}` included), conversions such as `domain.Email(s)` and `new(T)` belong to domain and infrastructure, which restores persisted state with literals; `T{}` returned beside an error other than `nil` and `T{}` that a value is compared with are placeholders any layer writes; `var x T` declares a variable a factory assigns later; test support packages (`*test`) are exempt | error | custom | types | always | implemented |
| `ddd/pure-mapping` | design | a mapping (a function between a domain type and a DTO or data object: its inputs, receiver included, are only values of one side and its result is the other, plus an optional error) maps values only: Repositories, Transactors and I/O live in its callers; a function from a data object to a query read model has a domain type on neither side and lies outside the rule; application maps aggregates to DTOs, and a mapping that returns an aggregate from an application type obtains it from a factory; test support packages (`*test`) are exempt | error | custom | types | always | implemented |
| `ddd/convert-copy-mutable-fields` | design | a mapping between a domain type and a data object (as `ddd/pure-mapping` defines it) copies the `[]byte`, slices and maps it reads from its input into its result; a value the mapping builds or decodes, and one it places in a value it encodes, share nothing | warning | custom | types | always | implemented |
| `ddd/no-stale-aggregate-reuse` | design | a function saves an aggregate after its last change: once `repo.Save(ctx, agg)` runs, or the call that runs a callback saving it such as `transactor.Within`, `agg` is only read, assembled or drained, until the function loads or takes another aggregate into it, as each turn of a loop over aggregates and a retry that reads the aggregate again do; a change is a field assignment or a call of a pointer-receiver method returning nothing or only an `error`, the invariant check `Validate()` excepted | error | custom | ssa | always | implemented |
| `ddd/cqrs-query-read-only` | design | `application/query` reads through its own query repository; Transactor, Dispatcher, idempotency Guard, task Enqueuer, the `message/inbox` types and domain Repositories belong to use cases | error | symbol | types | always | implemented |
| `ddd/transport-thin-adapter` | design | transport calls application use cases and queries, which own domain Repositories and the Transactor | error | symbol | types | always | implemented |
| `ddd/port-no-lifecycle-methods` | design | domain and application ports name business capabilities; `Start`, `Close` and `Shutdown` that take nothing but a context belong to the runtime in `internal/pkg/runtime`, while one that takes a business value is a business operation; a handle a port method returns, such as a subscription, may have `Close` | error | custom | types | always | implemented |
| `ddd/no-wrapper-for-adopted-contracts` | design | code depends on `transaction.Transactor`, `event.Dispatcher`, `message.Publisher` and `task.Enqueuer` directly rather than on a local interface restating them, which is one that declares a method with the name and signature of theirs, alone or beside other methods; an interface whose one method has the signature of `Within` under another name restates the Transactor (heuristic: a port that runs a callback for another purpose, such as under a lock, is reported too) | warning | custom | types | always | implemented |
| `ddd/one-port-per-authority` | design | a context reaches each authority, the other context, whose contracts count as one, or the system known by the client module, that its Port adapters read in the methods implementing the Port, through one Port per layer (domain, application) named after the authority; a Port that embeds another extends it; adapters reaching only `net/http` stay out of scope | warning | custom | types | always | implemented |
| `ddd/rpc-through-client` | design | a context calls an RPC contract through the `...Client` connect generates: the generated `...Handler` interface is named in transport, which implements it, and in the context root package, which registers it; `_test.go` files are exempt | error | custom | types | always | implemented |

## Errors and logging

| ID | Kind | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|---|
| `err/oops-at-origin` | style | an error a library outside the module and go-jimu creates (`errors.New`, `fmt.Errorf` without `%w`, `ctx.Err()`, a decoder's error) becomes an `oops` error where the module first takes it over; each layer above adds its own context with `oops.With(...).Wrap`, which `oops` merges; errors combined with `fmt.Errorf` `%w` or `errors.Join` or passed up by `errgroup.Group.Wait`, and the error a method returns from the same-named method it delegates to (a `Read` over an `io.Reader`, so `io.EOF` stays comparable) pass up as they are; test support packages are exempt | warning | custom | ssa | always | implemented |
| `log/no-pii-in-logs-or-oops` | style | `slog`, logger and `oops.With` keys name identifiers and outcomes, leaving secrets and PII (`password`, `token`, `dsn`, `authorization`, `email`, ...) out; a key ending in `id` or `ref` names a secret's identifier, such as `secret_ref`, and is allowed | error | custom | syntax | always | implemented |
| `log/use-ctx-and-logging-error` | style | services log through `log/slog`; with a ctx in scope they use the `*Context` or `LogAttrs` forms; errors go through `logging.Error(err)`; keys are snake_case | error | symbol | types | always | implemented |
| `log/no-log-and-return-or-silent-drop` | style | a path through a function logs an error or returns it: one that returns the error, or a call's result made from it, leaves logging to the caller that handles it, and one that handles the error, logging it and returning another result, logs it there; best-effort handlers that swallow an error log it | warning | custom | ssa | always | implemented |

## Persistence, schema and configuration

| ID | Kind | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|---|
| `schema/table-owner` | design | every `CREATE TABLE` in `migrations/<db>/schema.sql` names one owning context or runtime package with `-- Owner:` | error | artifact | artifacts | schema | implemented |
| `schema/table-owner-exclusive` | design | `TableName()`, by which xorm finds a Data Object's table, maps only tables the context owns | error | artifact | artifacts | schema and xorm | implemented |
| `schema/sql-cross-owner` | design | constant SQL and `go-sqlbuilder` table calls in a context or an `internal/pkg/runtime` package name only tables that owner owns (heuristic: the table after `FROM`, `JOIN`, `INTO` or `UPDATE` in a constant string that starts a statement, or the table argument to a `go-sqlbuilder` table method); test support packages are free | error | artifact | types | schema | implemented |
| `schema/columns-by-table-role` | design | each table carries the columns of its role, named by `-- Role:`: `aggregate` (the default when the line is absent) `id`, `version`, `created_at`, `updated_at` and optional `deleted_at`; `append-only` `id` and `created_at`; `child` (an aggregate's child entities, saved with its root) and `projection` any columns | error | artifact | artifacts | schema | implemented |
| `schema/patch-header` | style | every patch in `migrations/<db>/patches/` starts with `Intent`, `Compatibility` and `Reversal` comments | error | artifact | artifacts | schema | implemented |
| `schema/database-matches-adapter` | contract | a service has one transactional database: its contrib transaction adapters (`transaction/xorm` and `transaction/mysql` on MySQL, `transaction/pgx` on PostgreSQL) run on one of MySQL and PostgreSQL, and `migrations/mysql/` or `migrations/postgresql/` is the directory of that one | error | artifact | artifacts | always | implemented |
| `schema/prohibited-types-and-ddl` | style | schemas use exact types and plain tables. The keyword precheck flags, on MySQL, `FLOAT`, `DOUBLE`, `REAL`, `ENUM`, `SET`, `TIMESTAMP` and `DATETIME`; on PostgreSQL, `REAL`, `DOUBLE PRECISION`, `FLOAT`, `MONEY`, `TIMESTAMP` without time zone, `TIME WITH TIME ZONE`, `CHAR`, `VARCHAR`, `SERIAL` and `CREATE TYPE`; on both, `FOREIGN KEY`, `TRIGGER`, `PROCEDURE`, `FUNCTION`, `VIEW` and `EVENT`, the last five and `CREATE TYPE` in the patches too, where a table's comparison with `schema.sql` leaves them unseen; column types are confirmed by the integration test | error | artifact | artifacts | MySQL or PostgreSQL and schema | implemented |
| `schema/do-ddl-and-capability-sync` | contract | the columns of a Data Object that xorm maps with `TableName()` match the owning table, a column named as xorm reads the tag: the quoted name, else a bare word other than xorm's keywords and SQL types, else the field's name; on every database, each contrib store the service uses has its table | error | artifact | artifacts | schema | implemented |
| `schema/mysql-storage-and-collation` | contract | InnoDB, utf8mb4 and `utf8mb4_0900_bin` for tables (text columns inherit `utf8mb4_0900_bin` or declare `utf8mb4_0900_ai_ci`); store tables match the contrib store | error | integration test | real MySQL | MySQL | implemented |
| `schema/index-caps` | contract | at most 16 indexes per table and 5 key columns per index; on MySQL, 3072-byte keys (InnoDB itself refuses longer keys) | error | integration test | real database | MySQL or PostgreSQL | implemented |
| `schema/postgresql-storage` | contract | tables are logged, so they survive a crash, and a generated key is an identity column (`GENERATED ALWAYS AS IDENTITY`) | error | integration test | real PostgreSQL | PostgreSQL | implemented |
| `xorm/do-has-table-name` | design | structs xorm reads and writes as table rows (`Insert`, `Update`, `Get` by key) live in infrastructure or `internal/pkg/runtime` and implement `TableName() string`; query result shapes are free of it | error | tag | types | xorm | implemented |
| `sql/no-orm-autosync` | contract | the schema comes from `migrations/<db>/schema.sql` and its patches; xorm `Sync`, `Sync2`, `SyncWithOptions`, `CreateTables` and `CreateTable`, and the `CreateTable` of a contrib store, serve tests and test support packages | error | symbol | types | xorm or outbox or idempotency or inbox | implemented |
| `config/capability-and-topics-sync` | contract | `Option` fields, enabled modules and `defaults.yml` sections agree and implement `Validate() error`, declared, promoted or reached through a type alias, whose finding names the type the alias stands for; `message.Bind` kinds match `kafka.topics` in each `defaults.yml` that lists topics; a service whose message bus derives its topics from the bound handlers leaves `kafka.topics` out | error | artifact | types | always | implemented |
| `config/timeout-budgets` | contract | `max-poll-records × handler-timeout < rebalance-timeout` (60s when the key is absent), `idempotency.retention >= lease`, `outbox.max-backoff >= min-backoff`; deployment manifests are out of scope | error | artifact | artifacts | outbox or idempotency or messaging | implemented |

## Contracts

| ID | Kind | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|---|
| `proto/layout-and-no-internal` | design | local contracts live under `proto/<ctx>/{private,public,integration,task}/v<N>` with `go_package` under the generated-code root `buf.gen.yaml` names, followed by `<ctx>/<audience>/v<N>`; that root holds only generated code | error | artifact | artifacts | local contracts | implemented |
| `contract/breaking` | design | `buf breaking` against the merge-base for local public, integration and task contracts (with `#subdir` when the module sits below the git root); a module of `buf.yaml` outside git's tracking, such as a link to a dependency's contracts, is read from the work tree on both sides; `jimu.lint.json` rejects entries for it | error | buf | artifacts | local contracts | implemented |
| `proto/public-no-secret-fields` | design | public contracts expose what callers may see; `password`, `secret` and `token` fields belong to private contracts, except a credential a response issues to its own caller | warning | artifact | artifacts | local contracts | implemented |

## Dependency health and hygiene

| ID | Kind | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|---|
| `health/components-v1` | contract | `go.mod` requires `github.com/go-jimu/components` v1, the package layout the rules read; on an older major, every rule and rule clause keyed on component package paths (capabilities, dependency categories, known symbols) stays inactive | error | artifact | artifacts | always | implemented |
| `health/retracted-deps` | contract | go-jimu modules and jimu stay at versions their authors stand behind: every full run fails on a retraction whose rationale starts with `[critical]`, and a change to `go.mod` fails on any retraction; under `CI=true`, a retraction with the changed files unknown is an environment error | error | network | network | always | implemented |
| `health/stale-deps` | contract | go-jimu modules and jimu that `go.mod` already requires move to a supported version: the retractions `health/retracted-deps` leaves to this rule, and `Deprecated` modules; jimu itself moves to its newest release, since that release holds the current rules | warning | network | network | always | implemented |
| `hygiene/readme-pointers` | style | comments citing `"<Heading>" in README.md` point at a real heading | error | artifact | artifacts | always | implemented |

## Planned

| ID | Kind | Checks | Severity | Mechanism | Cost | When | Status |
|---|---|---|---|---|---|---|---|
| `obs/no-manual-span-in-business` | design | domain, application and transport leave tracing to the runtime: `go.opentelemetry.io/otel/*` is imported in infrastructure and `internal/pkg/runtime` | error | import | syntax | always | planned |


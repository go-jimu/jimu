# Change log

## v0.7.8

- Changed: the rules that follow a Repository write tell one by its
  signature, where they knew only a method named `Save`. A write is `Save`,
  or a method of a Repository declared in `domain` that returns only an
  `error` and takes, after its ctx, the aggregate by pointer or an ID, such
  as `Delete(ctx, order)` or `Remove(ctx, id)`. A method that takes a value
  records a fact beside the aggregate, and a Repository declared in
  `application` stores no aggregate, so neither counts.
  `tx/single-aggregate-per-within` now reports a transaction that saves one
  aggregate and deletes another; `outbox/dispatch-inside-tx`,
  `outbox/dispatch-recorded-events`, `idempotency/no-local-write-in-do`,
  `inbox/join-tx-inside-tx` and `ddd/no-stale-aggregate-reuse` read the same
  writes. Their messages say "Repository write" or name the method called.
- Fixed: `wiring/handlers-bound-in-module` took an outbound Port that
  receives a Domain Event for an unbound handler, since its method has the
  shape a typed `Bind` takes (go-jimu/jimu#79). The shape now marks a
  handler only on a concrete type declared in `application` or `transport`;
  a type that implements a registration interface is a handler wherever it
  is declared. `ddd/handler-single-delegation` reads handlers the same way.
- Fixed: the same rule reported a handler that is bound by a registration
  function of another package handed over by name, such as
  `fx.Invoke(tasks.Bind)`, or in a function handed to a helper of the
  service, such as a message bus's `Handlers(func(...) Binding)`.
- Fixed: the same rule missed an unbound handler in an `fx.Out` struct,
  which it knew only as the type of its fixtures: fx declares `fx.Out` as an
  alias of a dig type.
- Changed: `tx/single-aggregate-per-within` counts a Repository write that
  takes a slice of aggregates, such as `SaveAll(ctx, orders)`, as many. It
  reported the loop over `Save`, and the same loop moved into the Repository
  passed. The message of both now says what to do with a list: commit each
  item in a use case of its own, or, when the list holds as a whole, make
  the batch an aggregate. It asked for an Event Handler reacting to the
  first aggregate's event, and a list has no first one.
- Changed: `docs/principles.md` (Rule lifecycle) says what a rule is
  admitted for, how far it reads, where an error no check can tell
  precisely is taught, and what a clean run proves.

## v0.7.7

- Fixed: when `add` cannot tell the service's database, its error names
  `contrib/transaction/mysql` as the MySQL adapter, the one its files use. It
  named `contrib/transaction/xorm`, which v0.6.1 replaced.
- Changed: `explain` and the docs state how rules read a service on
  `database/sql` or pgx first, and name xorm where a rule reads it. What the
  rules report is unchanged.

## v0.7.6

- Changed: one aggregate per transaction holds without exception, and
  `docs/principles.md` says why a joint change a design makes on purpose is
  not recognised (go-jimu/jimu#76). The message of
  `tx/single-aggregate-per-within` and `explain` name the way out they left
  open: a course between aggregates that can stop or be refused half way is
  an aggregate of its own, with a transfer between two Wallets as the
  example. An atomic rule asks for the aggregate that owns it, not for the
  aggregates at hand to be merged. What the rule reports is unchanged.

## v0.7.5

- Changed: `tx/no-within-in-loop` reads the loop a function writes and
  stops there. A loop another function holds, which runs a function value
  it is passed once for each item, lies outside the rule again: v0.7.3
  followed function values through helpers and across packages to find it
  (go-jimu/jimu#71), which was analysis for the sake of closing one more
  way to write the loop. The rule's aim is the plain loop over items held
  in memory; the Fan-out principle holds for the other forms without a
  check. Function summaries no longer carry `runs_each_params`.

## v0.7.4

- Changed: `tx/no-within-in-loop` leaves alone a `range` over what a call
  that takes the ctx returned in the same function: the items a query lists
  until each is handled, such as orders past their deadline. v0.7.3 asked
  for `sweep.Each` there, a package components has withdrawn (v1.1.1): it
  was a loop with failure collection, and the rule verified little behind
  its name. The rule no longer knows `sweep.Each`. It aims at the loop over
  items held in memory, which stay a task or a Domain Event for each; that
  the call reads persisted state and that each commit takes its item out of
  the list are the author's to hold.

## v0.7.3

- Changed: the Fan-out principle asks where the record of the items left
  is, and `tx/no-within-in-loop` follows it (go-jimu/jimu#72). Items the
  context's own state lists until each is handled, such as orders past
  their deadline, are swept with `sweep.Each` (components v1.1.0), which
  the rule counts once where it is called; v0.7.2 held them to a task for
  each item. Items that exist only in what started the work stay a task or
  a Domain Event for each. The rule reports `sweep.Each` whose `due`
  function calls nothing, since it lists what it was handed. Both rules'
  messages and `explain` name the three forms.
- Fixed: `tx/no-within-in-loop` reports a transaction passed as a function
  value to a function that runs it once for each item: a helper that holds
  the loop and calls its callback, one that hands its callback to a worker
  pool in a loop, and one that passes it on to such a function, in the
  package or in another package of the service. v0.7.2 reported the loop
  only where the use case wrote it (go-jimu/jimu#71).

## v0.7.2

- Fixed: `tx/no-within-in-loop` and `ddd/handler-single-delegation` sent a
  batch whose items each commit alone to each other. `docs/principles.md`
  names the owner (Fan-out): the use case that starts the batch enqueues
  one task for each item, or dispatches one Domain Event for each in the
  transaction of the change they follow from, and the handler of one item
  calls the use case that commits it. Both rules' messages and `explain`
  say so; `tx/no-within-in-loop` no longer advises moving the loop to a
  transport or task handler (go-jimu/jimu#69).
- Changed: `tx/no-within-in-loop` reports a transaction a loop hands to
  other code as a function value, such as a worker pool's `Go`, and one
  opened in a range over an iterator function. Both passed before.

## v0.7.1

- Fixed: `tx/no-nested-within`, `tx/no-within-in-loop`,
  `tx/single-aggregate-per-within` and `ddd/handler-single-delegation`
  report each use case, transaction or handler that reaches a repeat
  through a shared helper. The diagnostic is at the statement of the
  function that nests or repeats: the `Within`, `Save` or use case call, or
  the call to the helper that makes it, where it was inside the helper and
  showed one caller for each helper. A repeat a helper makes by itself is
  reported once, in the helper. A full run counts every one, and an
  exemption's scope names the function that repeats; one scoped to a helper
  for a repeat its callers make matches nothing now and moves to those
  callers (go-jimu/jimu#67).

## v0.7.0

Deepens `jimu lint`'s static analysis engine with unified intra-package SSA
dataflow primitives, local indirect-call resolution, topological cross-package
`go/analysis` `ObjectFact` summaries, static `fx` wiring graph evaluation,
narrower per-package cache fingerprints, exemption count ratcheting, and eight
high-value contract and design rules (go-jimu/jimu#65).

- Added: `tx/no-goroutine-tx-ctx` flags `go` statements, `errgroup.Group.Go`
  and `sync.WaitGroup.Go` callbacks inside a transaction callback that capture
  or pass the transaction's `ctx` without `transaction.Detach(ctx)`.
- Added: `outbox/dispatch-recorded-events` reports saving an aggregate value
  after an event-recording method or factory ran on it, found through
  cross-package `RecordsEvents` summaries, while that value's events stay
  undrained. Draining the events and returning them hands them to the
  caller; returning the aggregate does so no longer.
- Added: `tx/no-within-in-loop` reports a transaction an application
  function opens in a loop, directly or through a function that opens one on
  the ctx it is given, in the package or in another. A retry written as a
  loop is reported: the attempt moves into the callback of `retry.Do` or
  `retry.DoValue` with `retry.WithErrors`, which counts once. A loop over
  items that each commit alone moves to the transport handler or task
  handler that calls the use case, or becomes one Domain Event for each item.
- Added: `idempotency/no-local-write-in-do` reports local Repository `Save`
  calls inside `idempotency.Do` or `idempotency.Guard.Execute` callbacks,
  those in a transaction the callback opens included.
- Added: `inbox/join-tx-inside-tx` ensures `inbox.JoinTx` runs inside a
  transaction callback and guards subsequent writes behind the `duplicate`
  result.
- Added: `wiring/no-bare-goroutine-in-business` keeps unsupervised `go`
  statements out of business `domain` and `application` production code.
- Added: `lifecycle/contract-shape` ensures lifecycle components implement
  `lifecycle.Service` or `lifecycle.Runner` exclusively and leave goroutine
  startup out of `New*` constructors.
- Added: `obs/no-manual-span-in-business` keeps `go.opentelemetry.io/otel/*`
  imports out of `application` and `transport` (completing the planned rule).
- Changed: `internal/lint` now schedules packages in topological waves,
  supports standard `go/analysis` `ObjectFact` and `PackageFact` propagation
  (cached in JSON per package under `jimu-lint-cache-v2`), and excludes
  non-Go artifacts (`README.md`, `defaults.yml`, `schema.sql`, patches,
  `.proto`) and unrelated imports from per-package cache keys.
- Changed: `jimu.lint.json` enforces count ratcheting in full runs (`hits <
  count` fails and asks to lower `count`) and rejects duplicate or overlapping
  scopes for the same rule.
- Changed: `ddd/no-stale-aggregate-reuse` tracks `*ssa.Store` redefinitions on
  closure-captured `*ssa.Alloc` cells and cross-package mutating helpers;
  `ddd/convert-copy-mutable-fields` uses flow-sensitive SSA taint analysis so
  reassignments with `slices.Clone`/`maps.Clone`/`bytes.Clone` pass cleanly;
  `outbox/dispatch-inside-tx` checks `Save` runs before `DispatchAll`;
  `tx/no-nested-within` reports nested opens through a function of another
  package and follows `transaction.Detach(ctx)` into the function that opens
  the transaction; `log/no-log-and-return-or-silent-drop`
  traces multi-hop wrapped error returns; `tx/*`, `outbox/*` and
  `ddd/handler-single-delegation` resolve local function values, unexported
  same-package interfaces and cross-package function summaries.
- Changed: a function summary is the result of the analysis that follows
  same-package calls, so code moved between a package and a package it
  imports keeps its diagnostics: the Saves of a summary count one execution
  path, and a helper that saves on either branch saves once.
- Changed: `jimu lint <packages>` runs the fact analyzers on the service's
  packages the named ones import, so a package linted alone reads the facts
  a full run reads, and its cache entries serve a full run.
- Changed: `wiring/handlers-bound-in-module` evaluates `fx.Annotate`/`fx.As`,
  `fx.Out`/`fx.In` structs, `fx.Decorate` and same-package registration
  helpers; `wiring/lifecycle-last` flattens nested `fx.Options`.

## v0.6.1

Follows go-jimu/template's MySQL migration from xorm to `database/sql`,
`contrib/transaction/mysql` and `github.com/huandu/go-sqlbuilder`, and closes
the lint gaps that surface when a MySQL service runs without xorm.

- Changed: the MySQL skeleton (`jimu new` and `jimu add`) uses `database/sql`,
  `github.com/huandu/go-sqlbuilder`, `contrib/transaction/mysql`,
  `contrib/event/outbox/mysql`, `contrib/idempotency/mysql` and
  `contrib/message/inbox/mysql`, and drops xorm and `XormSlog`. Generated MySQL
  tables use `utf8mb4_0900_bin`, matching `mysqltest` and the template.
- Changed: `schema/sql-cross-owner` now folds compile-time constant string
  concatenations (such as `"SELECT " + columns + " FROM ..."`) and reads table
  arguments of `github.com/huandu/go-sqlbuilder` methods (`From`, `Join`,
  `JoinWithOption`, `InsertInto`, `Update`, `DeleteFrom`, `Struct.*`); the rule
  now requires types.
- Changed: `github.com/huandu/go-sqlbuilder` and `github.com/XSAM/otelsql` are
  categorized as database libraries, holding them to `arch/domain-denylist`,
  `arch/core-no-contrib-or-sdk` and `arch/provider-placement`, and keeping
  `*sqlbuilder.Struct` fields out of `ddd/one-port-per-authority`.
- Changed: `tx/no-raw-db-in-business` now also flags `sql.Open`, `sql.OpenDB`,
  `sql.Conn`, `sql.Tx`, `otelsql.Open` and `otelsql.OpenDB` in business code,
  and defaults its guidance and go doc target to `contrib/transaction/mysql`.
- Fixed: reading a cached `null` fact no longer passes a typed nil pointer to
  global rules (which panicked `arch/runtime-modules` on a warm cache hit).

## v0.6.0

`internal/pkg` holds what the service's packages reuse, as the name means
in Go: the runtime in `internal/pkg/runtime`, the clients of other systems
that several contexts share in `internal/pkg/clients`, and components such
as a clock in packages of their own. Rules read what code does before
where it imports from, and a package outside the service's homes belongs
to another program of the module or is reported (go-jimu/jimu#61).

- Changed: the runtime moves from `internal/jimu` to `internal/pkg/runtime`,
  and its root package is `runtime` (`runtime.Module`, `runtime.Lifecycle`,
  `runtime.Contribute`). `jimu new` and `jimu add` write there, and every
  rule that named the runtime reads it there. An existing service moves
  the directory, renames the root package and its imports, and goes one
  directory further up in the relative paths its test support packages
  hold, such as the path to `migrations/` in `mysqltest`. This takes back
  the directory v0.5.0 chose: a name of its own kept the runtime apart,
  and narrowed `internal/pkg` to code domain may import, which left a
  client several contexts share without a home.
- Changed: `arch/pkg-generic` is `arch/pkg-shared`. A package of
  `internal/pkg` outside `runtime` and `clients` may use what outer layers
  may, such as `net/http`, and a context's layer that imports it is held,
  in a full run, to what the package imports: domain importing a helper
  built on `http.Client` is reported at that import. It still imports no
  context, runtime module, client or contract, and its types keep names
  every domain leaves free. A finding about fx there now says to move the
  fx declaration to a runtime module and leave the package where it is.
- Added: `arch/pkg-shared` reports a function of a runtime module, a client
  or a context's infrastructure or transport that returns an interface a
  shared component declares. Such an interface is called inside `Within`
  because its implementations do no IO; one that needs a provider, such
  as a distributed lock, is a Port each context declares. v0.5.0 advised
  the reported form (the interface in `internal/pkg`, the implementation
  in the runtime), so a service that followed it restates the capability
  as a Port or records an exemption.
- Added: `arch/clients-library`: `internal/pkg/clients/<system>` holds a
  client of another system as a library in that system's language, which
  imports no context and no runtime module; the runtime provides its one
  instance and each context maps its types behind a Port.
  `arch/clients-shared` (warning) reports a client a single context
  imports, which belongs in that context's `infrastructure`.
- Added: `arch/program-boundary`: an entry under `cmd` that composes no
  context and no runtime module is another program, whose code sits
  outside the service's homes and shares with the service a wire contract
  alone. A package outside the contexts and `internal/pkg` that the
  service runs is reported; before, any `internal/<name>` passed as long
  as no context imported it. A context's infrastructure and transport may
  import such a wire contract, so `arch/layer-direction` leaves that
  import to this rule.
- Changed: `arch/domain-denylist`, `arch/core-no-contrib-or-sdk` and the
  other import rules read what a file uses of `net/http` and `log/slog`.
  The values (`http.Header`, `http.Cookie`, `http.Request`,
  `http.Response`, the status and method constants; `slog.Value`,
  `slog.Attr`, `slog.LogValuer` and their constructors) are free in domain,
  application and shared components, and a diagnostic names the symbol
  that does IO, such as `http.Client`. The two rules now need types.
- Changed: `docs/principles.md` places code by three questions (which
  program runs it, whether it is business, and which part of
  `internal/pkg` holds it otherwise) and says which conditions a rule
  holds and which the design decides; `explain workflow` carries the
  questions, and `explain` shows the form of a shared component, a client
  and another program.

## v0.5.0

A service keeps its runtime in `internal/jimu`, and `internal/pkg` holds
generic code every layer imports (go-jimu/template#67,
go-jimu/jimu#58).

- Changed: the runtime moves from `internal/pkg` to `internal/jimu`, and its
  root package is `jimu` (`jimu.Module`, `jimu.Lifecycle`,
  `jimu.Contribute`). `jimu new` and `jimu add` write there, and every rule
  that named the runtime reads it there. An existing service moves the
  directory, renames the root package and its imports, and renames the fx
  module names that follow the path.
- Changed: `internal/pkg` holds code free of business meaning and of
  providers, such as a clock the tests replace. Every layer imports it,
  domain and application included, so an interface declared there is
  generic code rather than a Port, and
  `tx/no-external-io-in-within` leaves a call on it inside `Within`.
- Added: `arch/pkg-generic`: `internal/pkg` holds generic code, which
  could be published as an open-source module unchanged. It imports what
  domain may, leaving the contexts, `internal/jimu`, contracts, loggers and
  clients to the packages that own them, and a full run reports an exported
  type there that carries the name of a domain type: that name belongs to
  a context's ubiquitous language. `docs/principles.md` restates why
  contexts share no kernel, and where a business fact, an identifier and a
  value object such as Money go.
- Added: `jimu feedback question`, for a finding the caller accepts whose
  conforming form it could not find; it is answered in `explain` or the
  skeleton, where a `problem` is answered in a rule. A `problem` and a
  `question` also ask what led to the reported code and how the service got
  past the finding, so a reshaped interface or an exemption reaches jimu.
- Changed: `explain <rule>` shows as code the form a rule accepts where a
  sentence leaves it open and neither the generated service nor a
  capability guide shows it: eleven rules, among them `arch/pkg-generic`,
  `ddd/rpc-through-client`, `err/oops-at-origin` and
  `tx/no-external-io-in-within`; others point to the topic or guide that
  holds the code. A section is held to
  what an agent would otherwise get wrong; the caps of five sentences a
  section and 6,000 words in all are gone.
- Changed: `arch/pkg-generic` alone reports an import of `internal/pkg`,
  fx, drivers and storage, cache, Kafka and task queue clients included, so
  every finding there names one place to move the code;
  `arch/provider-placement` leaves that directory to it.
- Changed: `explain workflow` sends a finding the caller takes for wrong to
  an exemption that names the issue, with the code left in the form the
  design asks for: the entry is reported once the rule is corrected, where
  reshaped code would stay as it is.
- Changed: `err/oops-at-origin` checks one thing: a library's error
  becomes an `oops` error where the module first takes it over. It leaves
  every later `oops.Wrap`, since `oops` merges the context of each wrap and
  prints each frame once, and a layer above the origin holds context the
  origin lacks, such as the operation and the entity's ID. `jimu explain
  err/oops-at-origin` tells a shared helper to leave those keys to its
  callers, as the innermost wrap wins on one key (go-jimu/jimu#59).
- Added: `ddd/rpc-through-client`: a context calls an RPC contract through
  the `...Client` connect generates, and the generated `...Handler`
  interface stays in the transport that implements it and the root package
  that registers it. `jimu explain ports` gives the shape for two contexts
  of one process: the client takes
  `connect.NewClient(connectinprocess.New(server.Registry()))`
  (go-jimu/jimu#57).
- Changed: `arch/pkg-runtime-modules` is `arch/runtime-modules`, and
  `arch/entrypoint-and-pkg-isolation` is
  `arch/entrypoint-and-runtime-isolation`; an exemption in `jimu.lint.json`
  takes the new ID.

## v0.4.2

- Changed: a new PostgreSQL service starts every connection's session in
  UTC, with `idle-in-transaction-timeout` and `statement-timeout` in the
  `postgresql` section of `defaults.yml` (30s each; `0` turns one off). An
  existing service takes `internal/pkg/database/database.go` and the two
  keys from a new one; behind a pooler in transaction mode, such as
  PgBouncer, the pooler tracks or ignores the two startup parameters
  (go-jimu/jimu#54).
- Changed: on PostgreSQL, `jimu add context` keys the Aggregate's table by
  `uuid` in place of `TEXT`, and `jimu explain
  schema/prohibited-types-and-ddl` names `UUID` among the column types
  (go-jimu/jimu#55).
- Changed: the handler `jimu add context` writes for a local contract
  answers `INVALID_ARGUMENT` to an `id` that is not a UUID, and passes the
  UUID's canonical form to the query.

## v0.4.1

- Changed: the go doc of `internal/pkg/database` in a new service states the
  contract `schema/database-matches-adapter` points at: the package opens the
  service's one transactional database, since a use case commits its
  Aggregates and the contrib stores in one local transaction
  (go-jimu/template#63, go-jimu/template#64).

## v0.4.0

A service runs on MySQL or on PostgreSQL (go-jimu/jimu#51).

- Added: `jimu new --database <mysql|postgresql>` creates the service on
  that database; the default is `mysql`. A PostgreSQL service is the
  template's `postgresql` branch: pgx with contrib's `transaction/pgx`,
  `event/outbox/pgx`, `idempotency/pgx` and `message/inbox/pgx`, SQL on the
  Executor of `DB.Session(ctx)`, `migrations/postgresql/schema.sql` and
  `internal/pkg/database/postgrestest`.
- Added: `jimu add context` and `jimu add capability` write the files of
  the service's database.
- Changed: `--db` is removed from `jimu add context` and `jimu add
  capability`. A service has one transactional database, so there was nothing to pick:
  `add` writes to `migrations/mysql/` or `migrations/postgresql/`, the one
  the service's contrib transaction adapter runs on. A script that passes
  `--db` gets a usage error; drop the flag.
- Changed: `make follow` and the Follow workflow compare the skeleton with
  both template branches: `TEMPLATE_REF` pins `master`, the MySQL variant,
  and `TEMPLATE_REF_POSTGRESQL` pins `postgresql`.
- Added: `schema/database-matches-adapter` (error) reports a service that
  uses the transaction adapters of both databases, or whose
  `migrations/mysql/` or `migrations/postgresql/` is the other database's.
- Changed: `schema/sql-cross-owner` is an error, where it was a warning. It
  also reads constant SQL in `internal/pkg` packages, test support packages
  aside, and table names in double quotes. On PostgreSQL it is the check of
  table ownership.
- Changed: `schema/prohibited-types-and-ddl` holds a PostgreSQL schema to
  PostgreSQL's types: no `REAL`, `DOUBLE PRECISION`, `FLOAT`, `MONEY`,
  `TIMESTAMP` without time zone, `TIME WITH TIME ZONE`, `CHAR`, `VARCHAR`,
  `SERIAL` or `CREATE TYPE`.
- Changed: `sql/no-orm-autosync` also reports `CreateTable` of a contrib
  store (outbox, idempotency, inbox; xorm, `database/sql` and pgx) outside
  tests and test support packages.
- Changed: `tx/no-raw-db-in-business` also reports `*pgx.Conn` and
  `pgx.Connect`, and its diagnostic names the adapter the service uses.
- Changed: `schema/do-ddl-and-capability-sync` checks the tables of the
  pgx and `database/sql` stores as it does those of the xorm stores.
- Changed: on PostgreSQL, `xorm/do-has-table-name`,
  `schema/table-owner-exclusive` and the Data Object columns of
  `schema/do-ddl-and-capability-sync` do not apply, since pgx declares no
  mapping to read; a Data Object or a statement that drifted from its table
  fails the context's integration test. `docs/rules.md` (The database)
  lists what applies where.
- Changed: a full `lint` run warns when the service has a database and no
  `migrations/<db>/schema.sql`, on either database; it warned for xorm
  alone.
- Fixed: the schema reader takes `"name"` for an identifier, `$tag$`
  bodies for text and `#` for an operator in `migrations/postgresql/`, a
  column's inline `PRIMARY KEY` for the table's key, and types of several
  words, such as `TIMESTAMP WITH TIME ZONE`, under one name.

## v0.3.7

- Changed: the skeleton's `.golangci.yml` drops depguard's `test-support`
  rule, as the template has: `arch/test-code-isolation` holds it for every
  test support package, where depguard held it for the six it named. A
  service `new` generated earlier may delete the rule once it runs jimu
  v0.3.6 or later (go-jimu/template#57).

## v0.3.6

- Added: `arch/test-code-isolation` reports code the service runs on that
  imports a test support package (`*test`), `testing` or a test library
  (testify, `go.uber.org/mock`, `golang/mock`, go-sqlmock, miniredis,
  testcontainers-go, goleak). Ten rules leave test support packages free
  on the premise that only tests reach them, and depguard in
  `.golangci.yml` held it for the packages it names alone, so a service's
  own `ordertest` could carry exempt code into an entry. `explain layers`
  and `docs/principles.md` (Service layout, Test code) give the reason
  (go-jimu/template#56).
- Changed: one definition of a test support package, a directory name that
  ends in `test` and is longer than `test`, `latest` aside. `tx/app-transactor-only`,
  `sql/no-orm-autosync`, `arch/provider-placement` and
  `arch/entrypoint-and-pkg-isolation` had also exempted packages named
  `test` and `latest`; the `ddd` rules and `err/oops-at-origin` had read
  the package name where they now read the directory name.

## v0.3.5

- Added: `health/stale-deps` warns when `go.mod` pins a jimu older than its
  newest release, and gives the version, `go get` and `go tool jimu lint
  ./...`. A release had reached a service only when someone looked for
  one. A full run reports it; components and contrib are as they were
  (go-jimu/jimu#46).
- Added: `explain upgrading-jimu` says how a service moves to another jimu.
  A `health` finding about jimu itself, a newer release or a retraction,
  points at it, where it had pointed at the go doc of components.

## v0.3.4

- Changed: `docs/principles.md` (Service layout) records why a service has
  no shared kernel between contexts; the rules are as they were
  (go-jimu/jimu#31).

## v0.3.3

Rules that misread legal code of a service `new` did not generate, found
while two existing services adopted `jimu lint`.

- Fixed: `schema/do-ddl-and-capability-sync` took a bare SQL type in an
  xorm tag, such as `int` in `xorm:"version int unsigned"` or `bigint` in
  `xorm:"bigint notnull"`, as the column name. It now skips xorm's SQL
  types and the keywords `not`, `unsigned`, `utc`, `local`, `cache` and
  `nocache`, and falls back to the field's name as xorm does
  (go-jimu/jimu#41).
- Fixed: `log/no-log-and-return-or-silent-drop` reported a function that
  logs an error on one path and returns it on another, such as one that
  logs a tolerated error and returns nil. It now reports a log call that a
  return of the same error follows (go-jimu/jimu#37).
- Fixed: `config/capability-and-topics-sync` advised a `Validate` method on
  a type alias, which does not compile when the alias stands for a type of
  another package. The finding now names the type the alias stands for and
  its package (go-jimu/jimu#39).
- Fixed: `tx/no-external-io-in-within` reported a dispatch made through a
  local interface as a Port call, and `outbox/dispatch-inside-tx` did not
  see such a dispatch outside the transaction. An interface method with
  the name and signature of `event.Dispatcher`'s `Dispatch` or
  `DispatchAll` now counts as a dispatch in every rule that reads one. A
  method that takes its events another way, such as a variadic `Dispatch`,
  stays a Port call, and the finding now names `event.Dispatcher` as the
  way events go (go-jimu/jimu#38).
- Changed: `ddd/no-wrapper-for-adopted-contracts` also reports an interface
  restating `event.Dispatcher`, and one that declares an adopted contract's
  method beside other methods, such as a Port joining `Within` and
  `Dispatch`. A service may see new warnings (go-jimu/jimu#38).
- Changed: `schema/columns-by-table-role` advises renaming a primary key
  under another name to `id`, where it had advised adding an `id` column
  beside it; what the rule reports is the same. `explain` says that a
  table another program writes is a `projection` (go-jimu/jimu#43).
- Added: a full run on a service that uses xorm and has no
  `migrations/<db>/schema.sql` warns on stderr, naming the schema rules
  that did not run and the layout they read; it had read like a service
  whose schema passed (go-jimu/jimu#40).
- Added: `explain schema-layout` says where jimu reads the schema, why the
  place has no setting, and how an existing service adopts it
  (go-jimu/jimu#42).

## v0.3.2

- Added: `jimu lint --summary` prints one line per rule and directory with
  its count and first finding, errors and design rules first, for a first
  run on existing code (go-jimu/jimu#35).
- Fixed: `ddd/handler-single-delegation` reported every method of an
  Application type that has one method a typed `Bind` takes. Outside
  transport it now checks the handler methods alone: the ones a
  registration interface declares or a typed `Bind` takes
  (go-jimu/jimu#33).
- Fixed: `arch/layer-direction` and `arch/domain-denylist` advised a Port
  for every import of `internal/pkg`. For a value without a runtime role
  they now name the place it moves to, and `explain layers` says the same
  (go-jimu/jimu#31).
- Fixed: `arch/entrypoint-and-pkg-isolation` reported a test support
  package (`*test`) outside the contexts for importing a context's layers,
  which a `_test.go` file may do and six other rules leave to test
  support (go-jimu/jimu#32).
- Fixed: `arch/layer-direction` and `arch/domain-denylist` reported a test
  support package in application or domain for importing the test support
  package of a runtime module, such as `internal/pkg/database/mysqltest`
  (go-jimu/jimu#32).

## v0.3.1

jimu is the one source for how a go-jimu service is written in Go, and
ddd-expert's House Style leads to it instead of restating it
(go-jimu/jimu#15).

- Added: `explain best-effort-vs-must-run` says where an Event Handler of
  either kind lives and how a best-effort one is bound.
- Added: `explain transactions` says how a repository saves and loads an
  aggregate that spans several tables.
- Changed: `ddd/one-port-per-collaborator` is `ddd/one-port-per-authority`,
  and every document says authority for the other context or system a Port
  reaches, the word ddd-expert's designs use. Rename the rule in the
  exemptions of `jimu.lint.json`.
- Added: `explain aggregate-boundaries` names the Domain Service, a
  decision that reads several aggregates and changes none; it had called
  every use case that loads several aggregates a boundary to redraw.
- Changed: `docs/architecture.md` (Output contract) records what an agent
  product holds beside jimu and what it reads of jimu.

## v0.3.0

`add` takes what it adds first and adds capabilities (go-jimu/jimu#19),
and `feedback` says how to report back to jimu (go-jimu/jimu#17).

- Changed: `jimu add <name>` is `jimu add context <name>`, with the same
  flags and result. `jimu add <name>` exits 2 and prints both forms.
- Added: `jimu add capability <outbox|idempotency|messaging|tasks>` adds a
  capability to a service created without it, as `new --with` renders it:
  its package under `internal/pkg`, its import, `Option` field and module
  in the entry's `main.go`, its section in `configs/<entry>/defaults.yml`,
  its tables in `schema.sql` with a patch
  `patches/<NNNN>_add_<capability>.sql`, and its modules through `go get`.
  `messaging` brings `outbox` when the service lacks it. The run builds the
  entry and `internal/pkg` and restores the service when that fails. A
  capability whose package exists is left as it is.
- Added: `--context <name>` prints the capability's guide for that context:
  the files to create, the options to add to the context's `Module`, the
  rules that apply and what to read, with the context's paths and names;
  `--json` carries it as `guide`. `add` writes nothing inside a context
  that exists, so on a service that has the capability the run changes
  nothing and prints the guide again.
- Added: `jimu feedback <problem|idea|praise>` prints how to send that
  feedback to go-jimu/jimu as a GitHub issue (go-jimu/jimu#17): to agree it
  with the person the caller works for, keep the service private and search
  for an existing issue, then the title `feedback(<kind>): <summary>`, the
  body with its `Environment` section filled in (jimu, Go, `components`
  and the capabilities present, without the module path) and the `gh issue
  create` command. jimu sends nothing itself. Without a kind it lists the
  kinds; `--json` gives the title, body and guide as one object.

## v0.2.3

Rules that went quiet where their recogniser had nothing to read
(go-jimu/jimu#25). Four of them report code they passed before; record what
a service already has in `jimu.lint.json`.

- Fixed: `wiring/handlers-bound-in-module` recognised a handler only by the
  registration interface it implements, which a handler bound with
  `event.Bind`, `outbox.Bind`, `message.Bind` or `task.Bind` does not
  implement, so a module that provided such a handler and bound it nowhere
  passed. A type is now a handler also by an exported method a typed `Bind`
  takes. `ddd/handler-single-delegation` reads the same handlers outside
  transport.
- Fixed: a use case that opens its transaction through an interface
  restating `Transactor.Within` left `tx/no-external-io-in-within`,
  `tx/no-background-ctx-in-within`, `tx/single-aggregate-per-within` and
  `tx/no-nested-within` silent, and made `outbox/dispatch-inside-tx` report
  `Save` and `DispatchAll` as outside a transaction. The transaction region
  now follows such an interface.
- Changed: `outbox/dispatch-inside-tx` reports `Save` and `DispatchAll` in a
  func literal that an unrecognised call runs, such as a port naming
  `Within` otherwise, once at that call and as a transaction the rules
  cannot follow, where it reported each as outside a transaction.
- Changed: `ddd/no-wrapper-for-adopted-contracts` also reports an interface
  whose one method has the signature of `Within` under another name. It is
  a heuristic: a port that runs a callback for another purpose is reported
  too.
- Fixed: `arch/entrypoint-and-pkg-isolation` kept `cmd` out of a context's
  layers and let every other package outside the contexts in, such as an
  `internal/wiring`. Every package outside a context now reaches it through
  its root package.
- Fixed: `arch/layer-direction` let application, infrastructure, transport
  and the context root package import a package of the module outside the
  contexts and `internal/pkg`, a shared kernel between contexts.
- Fixed: `schema/prohibited-types-and-ddl` read `schema.sql` alone, so a
  view, trigger, routine or event that only a patch creates passed; the
  integration check compares tables. The rule now reads the patches for
  these objects.
- Fixed: the `ddd/pure-mapping` row in `docs/rules.md` read as covering a
  mapping from a data object to a query read model; the rule reads mappings
  with a domain type on one side, and the row says so.
- Fixed: `fsm/must-freeze` told the reader to declare the machine "in
  domain"; the rule asks for a package-level variable in any layer, and
  `fsm/transitions-outside-infra` places the transitions.
- Rule mutations may make a legal rewrite before their violation, and six
  new ones cover the cases above.

## v0.2.2

False positives found by running `jimu lint` on four services.

- Fixed: `ddd/no-infra-tags-in-domain` reported every `json` tag of a
  service on components below v1, where jimu cannot tell a Domain Event from
  another domain type; the `json` clause is now inactive there, as every
  clause keyed on component package paths is.
- Fixed: `ddd/no-infra-tags-in-domain` and `outbox/event-json-tags` missed
  the fields of an event declared from another type (`type OrderAccepted
  Confirmation`): the first reported their `json` tags and the second never
  checked them.
- Fixed: `arch/pkg-runtime-modules` and `wiring/context-module-shape`
  reported a `Module` as composed by no entry when the entry runs options a
  package it imports composes, such as `fx.New(app.Options())`.
- Fixed: `err/oops-at-origin` reported an `oops.Wrap` as a second wrap
  whenever the error came from a function of another package. A full run now
  reports it only when that function returns oops errors, so the first wrap
  of a sentinel stays; a run on some packages leaves these wraps unreported.
- Fixed: `ddd/convert-copy-mutable-fields` reported any slice or map a
  mapping assigns; it now reports those the mapping reads from its input.
- Fixed: `ddd/port-no-lifecycle-methods` reported `Start`, `Close` and
  `Shutdown` by name; a method that takes a business value is a business
  operation.
- Fixed: `log/no-pii-in-logs-or-oops` reported keys that name a secret's
  identifier, such as `secret_ref` and `token_id`.
- Fixed: `arch/provider-placement` and `tx/app-transactor-only` reported
  test support packages (`*test`).
- Fixed: `contract/breaking` stopped the run with exit code 2 when
  `buf.yaml` names a module outside git's tracking, such as a link to a
  dependency's contracts: the merge-base had none of its files, so the
  contracts there failed to compile. The module is now read from the work
  tree on both sides.
- Fixed: `ddd/no-stale-aggregate-reuse` reported a loop that loads or takes
  another aggregate on each turn, and a retry that reads the aggregate
  again, as a change after `Save`.
- Fixed: `config/capability-and-topics-sync` missed a `Validate` reached
  through a type alias or promoted from an embedded type, and compared
  `message.Bind` kinds with `kafka.topics` in a `defaults.yml` without that
  key.
- Fixed: the transaction rules stopped at a callback handed to a helper,
  such as `received.Once(ctx, inbox, msg, fn)` inside `Within`, so
  `outbox/dispatch-inside-tx` reported a `Save` and `DispatchAll` there as
  outside the transaction and the other `tx` rules saw none of the code. A
  call given the transaction's context now runs the callbacks it is handed
  inside the transaction. Expect findings the rules could not see before,
  such as a Port call or `Enqueue` in such a callback.
- Fixed: `tx/no-external-io-in-within` reported `JoinTx` and `Within` behind
  an interface restating `inbox.Inbox`, and a `Save` promoted from a
  Repository an interface embeds, as Port calls.
- Fixed: `wiring/handlers-bound-in-module` took a generated connect client,
  which has the methods of its handler, for a handler left unbound.
- Fixed: `outbox/handler-name-unique` and the other registered-value rules
  reported a constant as computed when a variable assigned once holds it or
  an unexported function of the package forwards it from its callers.
- Fixed: `ddd/one-port-per-collaborator` gave every Port of an adapter every
  collaborator the adapter holds; a Port now reaches what the methods
  implementing it read. A Port that embeds another extends it.
- Changed: `ddd/one-port-per-collaborator` counts the contracts of one
  context as one collaborator, so two Ports reaching its private and its
  public contract are reported once, as sharing the context.
- Changed: `github.com/ClickHouse/clickhouse-go` is a database client, which
  `arch/provider-placement` keeps in infrastructure and `internal/pkg`.
- Fixed: `arch/contract-visibility` reported the transport and root package
  of a context that serves a private or public contract another module
  defines, when the service has no context of the contract's name.
- Fixed: `err/oops-at-origin` took `errgroup.Group.Wait` for the origin of
  the error it passes up.
- Fixed: `ddd/convert-copy-mutable-fields` reported a value the mapping
  places in a value it encodes, which is no part of its result.
- Changed: the guidance of `log/use-ctx-and-logging-error` names
  `sloghelper.Error` for a service on components below v1.
- Changed: `ddd/create-through-factory` lets `T{}` pass where it creates no
  value a caller uses: returned beside an error other than `nil`, or as
  what a value is compared with (`docs/principles.md`, Domain objects).

## v0.2.1

Rule tests on a real service (go-jimu/jimu#16).

- Added: rule mutations. `make e2e` applies each patch under
  `internal/cli/testdata/mutations/<group>/<rule>/` to a generated service
  with two contexts, runs every rule, and requires that the patch's rule
  reports it and that no rule the patch does not name reports it. A rule test
  shows that an analyzer recognises a violation; a mutation shows that the
  violation compiles in a service that obeys every other rule, that the rule
  is active there, and which rules report the same change
  (`docs/architecture.md`, Rule mutations). `make verify` requires a
  mutation for every registered rule.
- Changed: a rule test fails when the rule is inactive on its own fixture,
  as `tx/no-raw-db-in-business` was: its fixture never used the transaction
  component, so a full run on it skipped the rule.
- Changed: the one-minute budget of `make e2e` covers the `new` and `add`
  gates; the mutations run in the same job outside it.
- Added: one rule reports each violation (`docs/principles.md`, Rule
  lifecycle). Where two rules met on the same code, one now reports it and
  the other's `Checks` names that rule:
  - a blank database driver import in application or transport:
    `arch/provider-placement`;
  - domain importing another context's task contract:
    `arch/context-isolation`;
  - a context package beside the layers, and a top-level `internal/pkg`
    package with a generic name and no `Module`:
    `arch/no-generic-package-names`;
  - `message.Publisher` in application or domain:
    `arch/core-no-contrib-or-sdk` and `arch/domain-denylist`, which report
    the import; `message/publisher-placement` decides transport, and accepts
    the context's root package passing a Publisher to the bindings it wires;
  - `task.ExecutionInfoFromContext` in domain: `arch/domain-denylist`.
- Fixed, each found by a mutation of the generated service:
  - `ddd/no-stale-aggregate-reuse` reports a change after a `Within` whose
    callback saves the aggregate, the shape every generated use case has,
    and leaves `Validate()` and value-receiver methods alone.
  - `ddd/no-wrapper-for-adopted-contracts` recognises a restated `Within`
    whose callback names its parameter.
  - `ddd/pure-mapping` counts as I/O a call that takes a context, or a call
    into `net`, `net/http`, `os` or `database/sql` that fails or takes one
    of their handles, so `net.ParseIP` maps a value.
  - `ddd/no-infra-tags-in-domain` allows json tags on an event payload type
    with its own `MarshalJSON` or `MarshalText` and on the types it reaches.
  - `task/kind-unique-and-periodic` reports `task.WithID` on a periodic task
    built with any constructor (`NewJSON`, `NewProto`, `NewEncoded`,
    `SchemaRegistry.New*`), where it read `task.New` alone.
  - `outbox/markdone-tail` reports an effect after `Within(ctx,
    outbox.MarkDone)`, where `MarkDone` is the callback itself.
  - `retry/predicate-safety` reports `WithIf(func(err error) bool { return
    err != nil })`: retry passes non-nil errors only, so it is always true.
  - `outbox/publish-pure-translation` gives an unset `Outgoing.OccurredAt`
    or `Payload` its own guidance: publishing fails the record.
  - `config/capability-and-topics-sync` checks the kinds `message.Bind`
    subscribes, a func literal and a constant `WithKind` included, where it
    read every function shaped like a Message Handler; its cost is `types`.
  - `arch/provider-placement` checks Kafka, asynq, storage-client and fx
    imports in every package of the service, such as `internal/broker`;
    its storage-client message also fits configuration in `cmd`.
  - `arch/entrypoint-and-pkg-isolation` names an RPC contract from another
    module by what is known of it: a context of the service may serve it.
  - `fsm/state-label-format` checks untyped and `string` constants where
    they become an `fsm.StateLabel`.
  - `fsm/must-freeze` reports `fsm.MustFreeze` in a function literal held
    by a package-level variable; a literal called in place passes.
  - `err/oops-at-origin` exempts a method delegating to the same-named
    method, and reports a function that shares the name of what it calls.
  - `hygiene/readme-pointers` reports at the line citing the heading, and
    every stale citation of a comment group.

## v0.2.0

The template leads and the skeleton follows (go-jimu/jimu#23).

- Changed: runtime code is written and fixed in go-jimu/template first, and
  the skeleton carries it. `make follow` checks the skeleton with every
  capability against the template commit `TEMPLATE_REF` pins, in CI on every
  pull request; the `Follow` workflow checks the template's `master` daily
  (`docs/architecture.md`, Following the template).
- Changed, from go-jimu/template#54. A service generated before this release
  keeps its own copy of the code and is not affected.
  - `messagebus` wraps every Message Handler in `message.Observing` beside
    `message.Logging`: one span per run, as tasks have.
  - `kafka.rebalance-timeout` (default `60s`) replaces the constant, and
    `Option.Validate` checks the batch budget against it.
  - The `mysql` keys are kebab-case: `max-open-conns`, `max-idle-conns`,
    `max-idle-time`, `max-lifetime`.
  - `database.Option.DSN` returns the charset error; an `outbox` or
    `idempotency` owner without a hostname logs why through the new
    `pkg.Hostname` before the component falls back to a random name.
  - `connectrpc` logs mounted procedures with the start context.
- Changed: `config/timeout-budgets` compares `max-poll-records ×
  handler-timeout` with `kafka.rebalance-timeout`, 60s when the key is
  absent, and its guidance names the third way out, raising that timeout.
- Changed: `async/middleware-order` also reads `[]task.Middleware` literals,
  so a chain built in one place and spread into `task.Chain` is checked. It
  covers tasks alone: `message` has no `Recover`, since the Kafka consumer
  recovers a Message Handler's panic as `ErrHandlerPanic`.

## v0.1.2

Review of the principles and rules (go-jimu/jimu#14).

- Fixed: the transaction principle (`docs/principles.md`, `explain
  transactions`) required the domain command before every transaction
  callback, which breaks a retried state-dependent command under
  `idempotency.DoWithin` or a redelivered one under `inbox.JoinTx`. A use
  case now runs its command after every gate (idempotency replay, inbox
  deduplication, `FOR UPDATE` lock); without one, the short callback with
  `Save` and `DispatchAll` stays the default.
- Changed: rule IDs name their rules and change whenever a clearer name
  helps; aliases and the deprecated-ID notices of `--rules`, `explain` and
  `jimu.lint.json` are removed. Renamed: `lifecycle/last-in-fx-options` →
  `wiring/lifecycle-last`, `lifecycle/runtime-name-unique` →
  `wiring/runtime-name-unique`, `lifecycle/no-init` → `wiring/no-init`,
  `ddd/outcome-unknown-before-cancel` → `tx/outcome-unknown-before-cancel`,
  `ddd/no-validate-tags-outside-domain` →
  `ddd/validate-tags-in-domain-or-transport`, `ddd/one-port-per-authority`
  → `ddd/one-port-per-collaborator`. Exemptions under an old ID, or on a
  rule split below (`schema/table-owner-exclusive`,
  `health/retracted-deps`, `fsm/contract-rules`), move to the new ID; an
  unknown ID in `jimu.lint.json` now says so and points here.
- Changed: severity is fixed per rule; a finding no longer carries its own.
  The constant-SQL heuristic of `schema/table-owner-exclusive` moves to the
  new `schema/sql-cross-owner` (warning); retractions that only warned and
  deprecated modules move from `health/retracted-deps` to the new
  `health/stale-deps` (warning). An unreachable module proxy is a skip
  notice locally and an environment error (exit 2), reported once, under
  `CI=true`, not a finding; so are unknown changed files under `CI=true`
  when a non-critical retraction needs them (fetch the base or pass
  `--base`).
- Changed: `fsm/contract-rules` is split into `fsm/must-freeze` (contract),
  `fsm/state-label-format` (style) and `fsm/transitions-outside-infra`
  (design).
- Changed: `tx/no-external-io-in-within` reports calls to Domain and
  Application Ports (interfaces without the `Repository` suffix, unless the
  context's domain implements them, generic implementers included) and
  `task.Enqueuer.Enqueue` inside transaction callbacks; its Publish,
  `net/http` and RPC-client checks, which layer rules already cover, are
  removed. Calls are classified by the interface they are made on, so a
  Repository composed of embedded interfaces is recognised.
- Changed: `ddd/handler-single-delegation` and
  `tx/single-aggregate-per-within` count per execution path, following
  same-package helpers: one use case or one `Save` per branch passes; a
  call or `Save` in a loop is reported. A use case is an exported
  application method taking `ctx` first, so command `Validate`, error
  `Code` and result accessors no longer count; func literals handed to
  other code, such as mux routes, are checked as separate handlers.
- Changed: `outbox/markdone-tail` is a contract rule (error): MarkDone may
  sit anywhere in its transaction callback, and an effect (a Repository,
  Port, publisher or enqueuer call, a dispatch or a transaction) after the
  transaction holding it is reported, as its go doc requires; logging and
  a retry loop's next attempt are not.
- Changed: `tx/no-raw-db-in-business` and `tx/no-background-ctx-in-within`
  are contract rules pointing at their go doc. Fixed:
  `tx/no-background-ctx-in-within` follows the callback's ctx through
  closures and loops.
- Fixed: `tx/outcome-unknown-before-cancel` reports only a function that
  matches both errors in the wrong order, and recognises `switch` cases.
- Changed: `ddd/create-through-factory` leaves infrastructure to restore
  with literals and check structure only; business invariants hold at
  creation and change. Any exported domain function returning the type and
  taking no value of it (such as `ParseEmail`) is a factory, also for
  `ddd/change-through-methods`; `new(T)` and literals of such types,
  `T{}` included, are reported in application and transport.
- Changed: `ddd/pure-mapping` leaves alone a mapping that creates an
  aggregate through its factory.
- Changed: `ddd/validate-tags-in-domain-or-transport` allows `validate` tags
  on transport types.
- Changed: `ddd/no-infra-tags-in-domain` and `outbox/event-json-tags` cover
  every struct an event's serialised fields reach in its domain package,
  through named, generic, slice, map and pointer types, stopping at types
  with their own `MarshalJSON`/`MarshalText`; tag rules also check fields
  of anonymous nested structs.
- Changed: `ddd/cqrs-query-read-only` also reports `task.Enqueuer` and
  `message/inbox` types in `application/query`.
- Changed: `wiring/context-module-shape` requires each context's module in
  `var Module`, composed by a `cmd` entry.
- Changed: `schema/columns-by-table-role` accepts `-- Role: child` (no
  required columns) and `-- Role: append-only` (`id`, `created_at`), and
  reports an unknown role.
- Changed: `arch/entrypoint-and-pkg-isolation` lets `internal/pkg` use
  message contracts from other modules, such as the identity contract
  `internal/pkg/actor` verifies; another service's RPC contract stays in a
  context's infrastructure.
- Changed: `tx/app-transactor-only` checks `*transaction.Manager` in
  application and transaction machinery in transport; a domain import of
  `transaction` is reported by `arch/domain-denylist`, a Transactor held in
  transport by `ddd/transport-thin-adapter`.
- Changed: Ports are named after their collaborator, with a method per
  capability (`Billing.Authorize`, `BillingPort`), in every diagnostic and
  document; Checks of `arch/provider-placement`,
  `arch/core-no-contrib-or-sdk` and the registered-value rules state what
  they check, and the latter points Kafka and asynq at `internal/pkg`.
- Fixed: `jimu new --with messaging` observes Kafka message handling
  (`kafka.WithObserver`), as the other async runtimes are.

## v0.1.1

- Removed: the CI dependency budget (`make budget`). The modules jimu adds
  to a service never reach its binary, and a dependency needing a newer Go
  only raises the service's `go` directive, which the toolchain resolves.
- Changed: CI tests on Go 1.26.x alone, sets buf up with
  `bufbuild/buf-action`, and caches modules and builds per job.

## v0.1.0

- Changed (breaking): replaced the 2022 interactive prototype, which
  downloaded the template's master branch and rewrote its module path,
  with the CLI below; see `docs/architecture.md` for the design and
  `docs/rules.md` for the rule catalog.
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
  txtar file pins the base output. `make e2e` (in CI, within a minute) runs
  `new` without capabilities and with every capability, then `go build`,
  `go vet` and `go tool jimu lint` on each; the template's CI runs the
  service gates (`make verify`, `make integration`, `make vulncheck`) on
  its infrastructure, which is `new` with every capability.
- Added: `jimu new --with outbox,idempotency,messaging,tasks` adds
  capabilities as layers: each brings its `internal/pkg` package
  (`outbox`, `idempotency`, `messagebus`, `task`) with its tests, its
  `main.go` module and `Option` field, its `defaults.yml` section and its
  `schema.sql` tables; a capability not chosen leaves no trace.
  `messaging` implies `outbox`; an unknown capability exits 2. `--json`
  reports the resolved capabilities. A golden txtar file pins each of the
  12 combinations.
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
  `go tool jimu lint`, through `GOLANGCI_LINT` (by default `go run` at
  `GOLANGCI_LINT_VERSION`, v2.15.0; set it to an installed binary to skip
  the build) with `--allow-parallel-runners`, with a `.golangci.yml` carrying the general Go checks jimu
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
  removes the patch with the rest.
- Added: `jimu lint` runs the rules on a service. It loads packages with
  the `integration` build tag and test files, builds the project model
  (package roles, capabilities, known components symbols, contracts
  recognised from generated-code headers and embedded descriptors), runs
  each rule per package in parallel, and on a full run (`./...` from the
  module root) runs global rules and checks exemptions. Findings print as
  text or `--json` with a `see` pointer (`go tool jimu explain <rule>`, or
  `go doc <package> <Symbol>` for a contract rule); `--rules` selects rules
  or `group/*`; exit codes 0, 1, 2. Lint makes no edits: findings are
  design decisions, so there is no `--fix`.
- Added: exemptions in `jimu.lint.json` with rule, scope (package, file,
  `file:Symbol`, `table:<name>`), count, reason and optional `until`. Full
  runs fail on stale and over-count entries; an expired entry fails a change
  touching its scope (compared with `--base`, default
  `origin/$GITHUB_BASE_REF` or `origin/HEAD`) and warns otherwise;
  `contract/*` entries are rejected.
- Added: `jimu explain` lists the documents, judgment topics and rule
  groups; prints a group's rules, a rule's kind and metadata with its
  section (or, for a contract rule, the go doc target that states the
  contract), a whole document, or a topic. The documents are `workflow`,
  one per DDD principle (layers, aggregates, transactions, events,
  contexts, persistence, runtime) and `style` for the house conventions,
  under 6,000 words in all; the
  judgment topics (aggregate boundaries, best-effort vs must-run, optimistic
  vs pessimistic locking, ports, read models, polling deadlines,
  expand/contract) are sections of them.
- Added: every rule has a kind, recorded in the registry and in
  `docs/rules.md`: `design` (a DDD principle), `contract` (the correct use
  of a go-jimu component, whose misuse fails silently at runtime) or
  `style` (a house convention). A design diagnostic leads from what was
  found to the abstraction it reveals as missing or misplaced, the DDD
  principle behind the rule, and the design change, then `See go tool jimu
  explain <rule>`; a contract diagnostic states the runtime consequence and
  the change, then `See go doc <package> <Symbol>`; a style diagnostic
  states the convention and its reason. Tests check every rule's messages
  against its kind's shape, that every design and style rule has one
  explain section and no contract rule has one, and that every go doc
  target exists in the known-symbol index or the skeleton.
- Added: `arch/context-isolation`,
  `arch/layer-direction`, `arch/domain-denylist`,
  `arch/core-no-contrib-or-sdk`, `arch/provider-placement`,
  `arch/contract-visibility`, `arch/entrypoint-and-pkg-isolation`,
  and `arch/no-generic-package-names`, all through the import policy
  table, on production files. Retired modules and test support packages
  are left to the skeleton's golangci-lint `depguard`.
- Changed: `arch/contract-visibility` costs `syntax`, since contracts are
  recognised from generated files without type checking; the rules' Checks
  texts in `docs/rules.md` state the target layout. `arch/core-no-contrib-or-sdk`
  also keeps `net/http` out of application, as the template's architecture
  test did.
- Changed: `arch/contract-visibility` accepts an unconventionally named
  external contract in the context root package too, which registers the
  handler serving it, as `add --contract` writes.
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
  `new` with every capability, `add order`, `add --contract` against a
  test IDL module, then `go build`, `go vet` and `go tool jimu lint`.
- Added: the lint project model reads artifact facts: `schema.sql` and
  patches (lexical; generated columns, partitions, prefix or descending
  indexes and escaped quotes read cleanly, unknown clauses are skipped),
  `-- Owner:` and `-- Role:` annotations, `configs/<entry>/defaults.yml`
  (with `${VAR:default}` defaults), local `.proto` files, `gen/` headers,
  `go.mod`, `buf.yaml`, `BUF_VERSION` and `README.md` headings. The
  `schema`, `MySQL` and `local contracts` capabilities come from them.
- Added: `schema/table-owner`, `schema/patch-header`,
  `schema/table-owner-exclusive`, `schema/prohibited-types-and-ddl`, `schema/columns-by-table-role`,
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
- Added: `tx/no-raw-db-in-business`,
  `tx/app-transactor-only`, `message/publisher-placement`,
  `task/no-exec-info-in-domain`, `ddd/cqrs-query-read-only`,
  `ddd/transport-thin-adapter`, `sql/no-orm-autosync` and
  `log/use-ctx-and-logging-error` through the symbol policy;
  `outbox/event-json-tags`, `idempotency/snapshot-json-tags`,
  `ddd/no-infra-tags-in-domain` and
  `ddd/no-validate-tags-outside-domain` through the tag policy;
  `outbox/handler-name-unique`, `idempotency/scope-unique`,
  `inbox/consumer-unique`, `task/kind-unique-and-periodic` and
  `lifecycle/runtime-name-unique` through registered values, whose
  duplicates a full run reports at every site.
- Changed: the Checks texts of these rules in `docs/rules.md` state the
  target, and `outbox/handler-name-unique` covers `outbox.NewHandler` too.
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
  `lifecycle/last-in-fx-options`, `lifecycle/no-init`,
  `ddd/handler-single-delegation`, `ddd/change-through-methods`,
  `ddd/create-through-factory`, `ddd/pure-mapping`,
  `ddd/no-stale-aggregate-reuse`, `ddd/convert-copy-mutable-fields`,
  `ddd/port-no-lifecycle-methods`, `ddd/outcome-unknown-before-cancel`,
  `ddd/no-wrapper-for-adopted-contracts`, `xorm/do-has-table-name`,
  `outbox/event-validate-receiver`, `outbox/publish-pure-translation`,
  `idempotency/fingerprint-no-secret`, `async/middleware-order`,
  `retry/predicate-safety`, `fsm/contract-rules`, `err/oops-at-origin`,
  `log/no-pii-in-logs-or-oops` and `log/no-log-and-return-or-silent-drop`.
  `ddd/change-through-methods` and `ddd/create-through-factory` apply to
  every domain type with invariants (a `NewXxx` factory or a `Validate()`
  method), conversions such as `domain.Email(s)` included; infrastructure
  restores with literals and validates, and test support packages
  (`*test`) are exempt. `ddd/pure-mapping` and
  `ddd/convert-copy-mutable-fields` find mappings by signature: inputs,
  receiver included, only of one representation (a domain type, or a DTO
  or data object of the package), the result the other plus an optional
  error; a function taking a ctx, a port, a repository or a plain value is
  no mapping. Application maps aggregates to DTOs only; it creates value
  objects from its inputs through their factories. `xorm/do-has-table-name` checks
  the structs xorm inserts, updates or reads by key, so query result shapes
  need no `TableName`. `err/oops-at-origin` reports a wrap of an error the
  module already wrapped, and an error a library outside the module and
  go-jimu creates (`errors.New`, `fmt.Errorf` without `%w`, `ctx.Err()`, a
  decoder's error) returned without its first wrap. `fmt.Errorf` with `%w`
  and `errors.Join` combine errors their operands carry, and a delegating
  method of the same name, such as `Read`, and `Unwrap` pass an error
  through; test support packages are exempt. The skeleton's connectrpc server wraps the ctx
  error it starts with.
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
  type-check, and packages are parsed only on a cache miss.
- Added: the skeleton's `make verify` runs `make lint`
  (`go tool jimu lint ./...`), so a new service checks itself with the jimu
  version it pins; `make e2e` runs `go tool jimu lint` on the services it
  generates.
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
- Fixed: an environment error in `contract/breaking`, such as contracts
  that `buf` cannot compile, stops only that rule: `lint` prints every
  other rule's findings and the summary, then the error on stderr, and
  exits 2 (`Result.Environment`).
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
- Added: `arch/pkg-runtime-modules`: every top-level package of
  `internal/pkg` exports a `Module` that an entry under `cmd` composes,
  directly or through another module. The skeleton's `telemetry`,
  `connectrpc`, `database` and `eventbus` packages now export their own
  `Module`, which `pkg.Module` composes.
- Added: `health/components-v1`: a service requiring `go-jimu/components`
  below v1 gets one error at `go.mod`, and every rule and rule clause keyed
  on components package paths stays inactive, since it would misread the
  older layout: no components capability, no dependency category for a
  components package (the components clause of `arch/domain-denylist`
  among them), and no known components symbol.
- Changed: every rule judges a package by its layer and by what its code
  does, never by a sub-package or file name, except `application/query`:
  handlers are recognised by the registration interface they implement
  (connect handler, `event.Handler`, message and task handlers) and bound
  through `Register*Handler`, `Bind` or `Subscribe` anywhere in the context
  root package; contracts, connect clients, caches and the database sit in
  any infrastructure package; transport may import runtime modules;
  `ddd/handler-single-delegation` accepts calls on what the one use case
  returned, such as a subscription's `Next` and `Close`;
  `ddd/port-no-lifecycle-methods` accepts `Close` on a handle a port
  returns; `tx/app-transactor-only` keeps transaction machinery other than
  the error values out of transport and domain.
- Changed: `task/kind-unique-and-periodic` accepts `<ctx>.<segments>.v<N>`
  and suggests a rename derived from the registered kind;
  `proto/layout-and-no-internal` reads the generated-code root from
  `buf.gen.yaml` (such as `gen/go`); `proto/public-no-secret-fields`
  accepts a credential a `*Response` issues to its own caller;
  `ddd/no-validate-tags-outside-domain` covers `internal/business` only.
- Added: jimu's CI runs `make budget`: it adds jimu to a checkout of the
  template, fails when that brings more than three modules into its
  `go.mod`, and fails when the service's `go` directive or a module jimu
  requires (`x/tools` among them) needs a Go newer than 1.26.

# Principles

What jimu asks of a service and why. `new` and `add` generate code that
already follows it, `lint` checks it, and `explain` teaches it. How jimu
itself is built is [architecture.md](architecture.md); the rules are
catalogued in [rules.md](rules.md).

## Rule kinds

Every rule is one of three kinds, recorded in the registry and in
[rules.md](rules.md):

| Kind | Guards | Authority for the rule's reason |
|---|---|---|
| `design` | a Domain-Driven Design principle: layer responsibility, aggregate and transaction boundaries, bounded-context isolation, Ports and their adapters, data ownership | jimu's `explain` principle documents |
| `contract` | the correct use of a go-jimu component or artifact, whose misuse fails silently at runtime (lost or duplicated messages, a handler never registered, a schema that drifts) | the component's go doc (components, contrib, or the package the skeleton generated); jimu restates none of it |
| `style` | a house convention with no design abstraction behind it, kept where agents drift from it: logging, error wrapping with `oops`, `init()`, schema patch headers | jimu's `style` document |

General Go checks that golangci-lint already offers stay out of jimu and
go to the skeleton's `.golangci.yml`.

## Ports and contracts

A design rule's scope follows from what each layer is for. The vocabulary
follows ddd-expert: a Domain-owned Port lives in `domain`, an Application
Port (named with the `Port` suffix) in `application`, and each is
implemented by a Port adapter in `infrastructure`. A Port's authority is
the other context or system it reaches, known by the contract package or
client module its adapter depends on. A context reaches each authority
through one Port per layer, named after the authority, whose methods are
that authority's capabilities. A decision that reads several aggregates
and changes none is a Domain Service, a function of `domain`; a Policy,
the reaction of a design to an event, is an Event Handler, a Message
Handler or a task in code, so the word names nothing else here.

Contracts and clients are judged by layer, never by file name or
sub-package:

- private and public contracts: the owner's transport serves them and its
  root package registers the handlers; other contexts call them from
  infrastructure through the generated client. Two contexts of one
  process meet through the contract as two services do: the client takes
  connect's in-process transport over the server's registry
  (`connectinprocess.New(server.Registry())`) in place of an HTTP one, so
  the call runs the interceptors and returns the Connect codes of a call
  over the listener, and splitting the contexts into two processes later
  changes the transport alone. A Go interface as a second kind of contract
  between contexts, the common shape of a modular monolith, would give
  every boundary rule two forms to read (go-jimu/jimu#57);
- integration contracts: the owner publishes them from infrastructure;
  other contexts consume them in transport and may read them in
  infrastructure;
- task contracts: the owner's application enqueues them and its transport
  handles them;
- other contexts' contracts and external clients (HTTP, gRPC, connect)
  belong anywhere in infrastructure and never in domain or application;
- `cmd` uses any contract.

Where a contract lives is decided per contract, not per service: one only
this repository uses lives in local `proto/`; one other repositories use
lives in an IDL repository, and the service depends on the Go module its CI
generates. `public` and `private` describe audience and compatibility, not
location.

## Service layout

What lint expects of a service, independent of the directories `new` and
`add` happen to generate:

- **Contexts.** `internal/business/<ctx>` holds the context's root package
  (its module, which an entry under `cmd` composes, its wiring and nothing
  else) and four layer packages: `domain`, `application`, `infrastructure`,
  `transport`. A package below a layer
  takes any name that states its responsibility (`application/command`,
  `transport/http`, `infrastructure/github`); names that state none
  (`common`, `shared`, `util`, `utils`, `helper`, `helpers`, `misc`,
  `models`) are reported in every layer. Any other top-level package of a
  context sits in no layer, so no layer rule can place it, and is reported.
  The layers are the context's own. The rest of the service, whichever
  package it is, reaches a context through the module of its root package
  and through its published contracts; a context imports, of the module's
  own packages, itself, `internal/jimu`, `internal/pkg` and contracts.
- **Roles by behaviour, not directory.** A handler is recognised by the
  registration interface its type implements (connect handler,
  `event.Handler`, message and task handlers) or by the method it hands to a
  typed `Bind`: a context, then one `event.Event`, or a `message.Message`
  or `task.Task` with its payload; contracts, publishers and
  connect servers by the layer that uses them. The one directory convention
  is `application/query`, the read side that `ddd/cqrs-query-read-only`
  checks: a read service has no type of its own to recognise it by, and a
  missed renamed directory is preferred to false positives. `add` keeps
  generating the conventional directories (`application/query`,
  `transport/connectrpc`, ...); lint does not require them.
- **Domain objects.** A domain type with invariants has a factory (an
  exported function of its domain package returning the type or a pointer
  to it, optionally with an error, whose parameters are all of other types,
  such as `NewOrder` or `ParseEmail`; `Sum(a, b Money) Money` is an
  operation) or a `Validate()` method. Application and transport create
  such a type, its zero value (`new(T)`, `T{}`) included, through a factory
  and change it through its methods; a variable a factory assigns later is
  declared with `var x T`. A `T{}` returned beside an error that is not nil,
  or one a value is compared with, is no value a caller uses and is written
  freely. Application maps aggregates to DTOs and takes an
  aggregate from its repository or a factory. A type with neither is plain
  data, such as a factory's parameter type (`domain.UserDraft`), which any
  layer builds freely. `validate` tags state business invariants on domain
  fields and wire-format checks on transport types, such as a
  `transport/http` request body in a service without a contract for it.
- **Restoring.** Infrastructure restores persisted state with literals and
  checks its structural integrity, such as a non-empty ID and
  `version >= 1`. Business invariants hold where state is created and
  changed, so stored state already satisfied them; tightening an invariant
  for data already stored is a data migration (`expand-contract`).
- **Transactions.** Application opens transactions. Transport matches only
  the `transaction` package's error values, to choose protocol codes, and
  domain leaves `transaction` to application. A use case runs its domain
  command after every gate, a check inside the transaction that can end the
  use case first: the replay of `idempotency.DoWithin`, the deduplication
  of `inbox.JoinTx`, the row lock of `SELECT ... FOR UPDATE`. Without a
  gate, loading and the command run before `Within`, and the callback holds
  `Save` and `DispatchAll`, keeping the transaction short; optimistic
  locking checks `version` at `Save`, so its load stays before `Within`.
  With a gate, the callback loads after it. A command that reads only its
  input, such as creating a User, may run before the gate. The callback
  calls Repositories (recognised by the `Repository` suffix), transaction
  participants such as `DispatchAll`, and domain code, Ports the context's
  `domain` package implements included; every other Port runs before
  `Within` or after commit, in a must-run Event Handler.
- **Runtime: `internal/jimu`.** It holds what lets business code run and
  makes no business decision: initialisation and composition of
  infrastructure (database, Kafka, Redis, telemetry, the connect server, an
  authentication interceptor) and capability components built on those
  (event bus, outbox, task, idempotency). Each top-level package exports a
  `Module` that an entry composes. It reaches a context only through what
  that context's module registers, and uses a message contract from
  another module, such as the identity contract its issuer publishes,
  directly; an RPC contract from another module belongs to the context
  that serves it from transport or calls it through a Port adapter in
  infrastructure. Domain and application
  import none of it; transport, infrastructure and other runtime modules
  may. It is the service's own code: `new` writes its first version and the
  service changes and extends it. The directory carries jimu's name
  because a general name brings a general meaning: `internal/pkg` reads in
  Go as code any package may share, so a service put there what was
  neither runtime nor business, the rules kept application from it, and
  the service restated it as an Application interface that the transaction
  rules took for a Port to another system (go-jimu/jimu#58).
- **Generic code: `internal/pkg`.** It holds generic code, which every
  layer imports, domain and application included: a clock the tests
  replace, decimal arithmetic. Code is generic when it could be published
  as an open-source module unchanged. Four tests say the same thing: its
  names lie outside every context's ubiquitous language; it holds neither
  business values nor a company's defaults; only an engineer would ask to
  change it; and a service of another business could use it as it is. So
  that domain may import it, it imports what domain may: value and
  algorithm libraries and its own packages, and none of the contexts,
  `internal/jimu`, contracts, loggers, clients, drivers or fx. A runtime
  module provides what the process needs one of, such as
  `fx.Provide(clock.NewSystem)`. An interface declared here is no Port: a
  Port names another context or system and lives in `domain` or
  `application`. It stays small and free of dependencies, because a
  context split into its own service takes a copy of it.
- **No shared kernel.** A business concept belongs to the context that
  owns it. Shared Kernel answers a problem this convention does not have
  and costs what it expects to need: it spares two teams the translation
  between their models, while a service has one team and its contexts
  already translate at a contract, in one process too; and it is the first
  thing to undo when a context becomes a service. Agents write the code,
  and they merge by name: in a service of three contexts, five of the six
  type names that two domains both declared (`Actor`, `Permission`,
  `Party` among them) named different models, each with the fields and
  methods its context needs. The same name is not the same model, which is
  what a Bounded Context means, so each context declares its own type and
  the repetition is the translation at its boundary. This replaces the
  earlier reason, that a value small enough to share is small enough to
  repeat: size is the wrong measure, since large generic code is shared
  and a one-line business rule is not (go-jimu/jimu#31).
  - A value object with a business name stays in each context that has
    the concept, and wraps the generic part: `internal/pkg` holds decimal
    arithmetic, and a context's `Money` adds the rounding, the currencies
    and the sign its business allows. Admitting `Money` by name would be
    the precedent for `Actor`.
  - A business fact several contexts must change together, such as a set
    of supported providers, has one owner: the upstream context publishes
    it in its contract, and a downstream adapter maps it into its own type
    and fails on a value it does not know. A set no context owns gets an
    owner named, or stays repeated.
  - An identifier of another context's Aggregate, such as a user ID,
    crosses as an opaque value of the owner's contract, and each context
    wraps it in its own type.
  - A value the runtime puts in the context, such as the caller behind
    `PersonFrom(ctx)`, stays with the runtime module that puts it there:
    transport reads it and passes it in the command, so a use case's
    signature shows its inputs.
  - `arch/pkg-generic` holds the first test: a type of `internal/pkg`
    named as a domain type is reported. The other tests
    have no check that reads them, so this document states them and the
    review of a service holds them. A list of the packages `internal/pkg`
    may hold would make each new one a reviewed act; it is left out while
    the name check shows whether agents need it.
- **The database.** A service has one transactional database, MySQL or
  PostgreSQL: a use case commits its Aggregates, the outbox, the
  idempotency records and the inbox in one local transaction, which one
  database alone can give. It is chosen when `new` creates the service and
  named by no setting: it is
  the database the service's contrib transaction adapter runs on
  (`transaction/xorm` and `transaction/mysql` on MySQL, `transaction/pgx`
  on PostgreSQL), else the one `migrations/<db>/` is named after. `new`
  renders that database's files, `add` writes to them, and rules activate
  on it. A second store with no transaction adapter, such as an analytics
  database under `migrations/clickhouse/`, sits beside it unchecked. Two
  adapters, or a schema directory named after the other database, are a
  finding, since no transaction spans the two and every tool reads one. A
  service that moves from one database to the other holds both adapters
  for a while and exempts the rule until the move ends.
  A rule that reads what a library declares applies where that library
  is; a rule about the model holds on every database and reads the
  evidence that database leaves. xorm declares a mapping, in tags and
  `TableName()`, so rules read it: a Data Object's columns against its
  table, and the tables a context maps. pgx declares none: the table and
  its columns are in SQL text, which a repository may write in more than
  one way, and a rule that recognised one of them would pass the others
  unseen. So on PostgreSQL jimu does not look for a Data Object's table;
  a Data Object or a statement that drifted from its table fails the
  context's integration test, which `add` generates, and table ownership
  is read from the SQL itself (`schema/sql-cross-owner`) on both
  databases. `docs/rules.md` names in `When` the rules that apply on one
  database alone (go-jimu/jimu#51).
- **Test code.** Test code is a `_test.go` file or a test support package:
  a package whose directory name ends in `test`, such as
  `internal/jimu/database/mysqltest`, `ordertest` or `net/http/httptest`,
  which holds what several tests share (a fixture, a fake, a harness).
  Rules about layers, providers, transactions and domain objects leave
  test support packages free, as they leave `_test.go` files, because a
  test builds the runtime its subject runs on and states the model
  directly. That holds only while no entry under `cmd` reaches them, so
  the rest of the service imports no test support package, nor `testing`
  and the test libraries. The name is the whole claim and lint holds the
  service to it: a package that the service runs on and whose name ends in
  `test` is reported where it is imported, and is renamed. golangci-lint's
  depguard matches a path prefix and would need every such package named,
  which a service's own test support packages never are
  (go-jimu/template#56).
- **Identity across services.** The caller's identity travels as a contract
  (published language) owned by the service that issues it. Inside a
  service one runtime module (such as `internal/jimu/actor`) verifies it,
  holds the one Go type for it and puts it in the context; transport reads
  it there and passes each context's own caller type in the command.

## Rule lifecycle

- `jimu lint` reviews code that AI agents write. A new rule, a new clause of
  a rule and a fix to one are admitted for an error an agent would write; an
  error an agent would not produce, such as one that only a person makes or
  a deliberate way around a rule, stays out.
- Severity is fixed per rule and is the only dimension: `error` fails lint,
  `warning` informs. An `error` rule ships once its false positives are
  fixed; a `warning` rule may be a heuristic whose known false positives
  its `docs/rules.md` row names, such as `schema/sql-cross-owner`. A
  service adopting a new or tightened rule records its existing findings
  as exemptions with a reason and `until`.
- A rule judges only what it recognises, so a recogniser reads what code
  does, such as the shape of a method or the signature of a call, before
  the name it carries: a handler is one by the method a `Bind` takes, and a
  transaction is one also behind an interface restating `Within`, and a
  dispatch is one also as an interface method with the name and signature
  of `event.Dispatcher`'s. To restate is to repeat the name and the
  signature; a method that takes its values another way, such as a variadic
  `Dispatch`, is a method of its own. Code a
  recogniser cannot place is reported as that, never as the opposite of
  what the rule looks for: `Save` and `DispatchAll` in a callback that an
  unknown call runs are reported at that call, as a transaction the rules
  cannot follow, and a package outside a context is held to the context's
  boundary like `cmd`.
- Each violation is reported by one rule. Where two rules' checks meet on
  the same code, the rule whose change resolves the cause reports it, and
  the other's `Checks` names that rule. An overlap that remains is recorded
  with its reason in a rule mutation
  ([architecture.md](architecture.md#rule-mutations)).
- An ID names its rule and changes whenever a clearer name helps.
- Implementing, renaming, changing or deprecating a rule updates its row in
  `docs/rules.md` and the `CHANGELOG.md` in the same change.

## Wording

Diagnostics, `explain` documents and command output are read by agents,
which act on the words they see. A violation is a symptom: it shows an
abstraction that does not fit the design. Every message leads from the
symptom to the design problem and from there to a design change, so the
agent fixes the model rather than moving code until the rule goes quiet.
Each step is stated as the target; a prohibition names the unwanted
behaviour and makes it more available.

- A design diagnostic reads: rule ID, position, then
  1. **found**: what the code does, as a plain fact;
  2. **design**: the abstraction this reveals as missing or misplaced, and
     the DDD principle behind the rule;
  3. **change**: the design adjustment that resolves it;
  4. `go tool jimu explain <rule>`.

  For example: `arch/domain-denylist [error]:
  internal/business/order/domain/order.go:5:8: internal/business/order/domain
  imports net/http (net/http). The domain model describes how a capability
  is reached instead of what the business needs, so a port is missing:
  domain expresses business capabilities and rules in its own language.
  Declare a Domain-owned Port named after the authority, with a method
  for each capability the domain needs (such as a Billing Port with
  Authorize), implement it with a Port adapter or repository in
  infrastructure, and inject it. See go tool jimu explain arch/domain-denylist.`
- A contract diagnostic reads found → the runtime consequence → the change
  → `See go doc <package> <Symbol>`, pointing at the component's own go doc
  rather than an `explain` section. Where a component's go doc does not yet
  state a contract a rule enforces, the component's go doc gets it; jimu
  does not carry the text instead. A `health` finding about jimu itself
  points at `go tool jimu explain upgrading-jimu`, since jimu is no
  component.
- A style diagnostic reads found → the convention and its reason → the
  change → `go tool jimu explain <rule>`.
- `explain` teaches design through a handful of principle documents, one
  per DDD principle (layers and dependency direction, aggregates,
  transactions and consistency, events and async reliability, contracts and
  context boundaries, persistence and schema, runtime), plus `style` for
  the style rules and `workflow`. Contract rules have no section; `explain`
  on one prints its metadata and its go doc target.
  Judgment topics are sections of the principle they belong to, and their
  names (`aggregate-boundaries`, `ports`, ...) print that section.
  Each design rule is a short section of one document: the misfit signal, the
  design question it raises, and the go-jimu shape that answers it.
  `explain <rule>` prints the rule's metadata, the document's opening and
  the section; `explain` alone lists the documents, topics and rule groups.
- The documents hold only what an agent cannot already know: go-jimu's
  conventions and the reasons behind them. Structure that `new` and `add`
  generate is taught by the generated code itself; a rule guarding it says
  which part drifted from the generated shape. The words go to the decisions
  the generators cannot make. General DDD, Go and SQL knowledge
  stays out, and an example appears where the go-jimu shape is not obvious.
  The whole corpus stays under 6,000 words.
- A prohibition appears only as a hard guardrail with no positive form, and
  then follows the target it protects.
- Tests check every registered rule's message and document against this
  shape.

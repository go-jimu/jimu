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
`add` happen to generate.

A directory is a declaration: code placed in a context's `domain` claims to
be that context's model, and code placed in `internal/pkg/clients` claims
to be a client several contexts share. Lint holds code to what its place
declares, which it reads from structure (who imports whom, which entry
runs it), from behaviour (whether it does IO) and from consistency across
the service. Whether the declaration is right is a question of meaning and
belongs to the design: whether a concept is business, which context owns
the relationship to another system, whether a program has a domain model at
all. ddd-expert decides those in the strategic and tactical design and its
auditor holds code to them; each item below says which of its conditions a
rule holds, and the rest are held by the design and its review
(go-jimu/jimu#61).

Code is placed by three questions, in this order:

1. Does the service process run it? If another program of the module does,
   it belongs to that program (Programs).
2. Does it carry a context's language or make a business decision? Then it
   belongs to the context that owns it (Contexts, No shared kernel).
3. Otherwise it is shared and neutral, and lives in `internal/pkg`: a
   module of `runtime` when the process starts or composes it, a package
   of `clients` when it speaks to another system for several contexts, and
   a package of its own otherwise.

- **Programs.** A module holds one service and may hold other programs: a
  program is an entry under `cmd` and the code it runs. An entry that
  composes a runtime module or a context is an entry of the service, and
  this layout describes the service. Another program, such as an agent the
  service uploads to a sandbox or a command-line client, has its code
  beside `internal/business` and `internal/pkg` under a name of its own. It
  imports no context and no runtime module, and shares with the service
  only a wire contract: a package both programs import, which imports what
  domain may. In the design it is another Bounded Context and the wire
  contract its Published Language, so a context reaches it from a Port
  adapter in infrastructure or handles what it sends in transport. Code
  whose core is IO, such as a proxy's connection handling, has no domain
  model for the layers to guard and is written as such a program instead of
  a context whose `domain` imports the network. `arch/program-boundary`
  holds the structure: a package outside the service's homes that the
  service runs is reported unless another program runs it too and it
  imports what domain may, and a package of another program that imports a
  context or a runtime module is reported. Before this rule a package
  under any `internal/<name>` passed every rule as long as no context
  imported it.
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
  own packages, itself, `internal/pkg` and contracts, and its
  infrastructure and transport also the wire contract of another program.
  A process that spans contexts, such as a saga, is a context of its own
  that reaches the others through Ports.
- **Roles by behaviour, not directory.** A handler is recognised by the
  registration interface its type implements (connect handler,
  `event.Handler`, message and task handlers) or by the method it hands to a
  typed `Bind`: a context, then one `event.Event`, or a `message.Message`
  or `task.Task` with its payload; contracts, publishers and
  connect servers by the layer that uses them. The runtime calls a handler,
  and the application calls a Port, whose method may take an event too, to
  tell another system of it; so the method marks a handler only on a
  concrete type declared in `application` or `transport`, where handlers
  live. The one directory convention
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
- **One aggregate per transaction.** A transaction saves one aggregate,
  without exception. What else has to change is placed by three questions,
  in this order:
  - does a delay cost only waiting? The other aggregate follows from the
    first one's Domain Event, in a must-run Event Handler;
  - can the course between them stop or be refused half way? What remembers
    how far it has come is an aggregate of its own, such as a Transfer
    between two Wallets, or a reservation one of them holds. Steps that can
    be refused come first, and the steps that finish or undo the course are
    accepted in every state;
  - does one rule bind them at every moment, with no state in between to
    remember? The aggregate that owns the rule holds what the rule reads
    and writes. It need not be the sum of the aggregates at hand, and
    contention on it is the cost of the rule.

  A form that marks a joint change as deliberate, such as a Domain Service
  that changes the aggregates it is handed, is not recognised: it shows
  nothing of whether the delay was weighed, and an accidental second `Save`
  would pass once wrapped in it (go-jimu/jimu#76).

  What a transaction saves is read from its Repository writes: `Save`, and
  any method of a Repository declared in `domain` that returns only an
  `error` and takes, after its ctx, the aggregate by pointer or an ID, such
  as `Delete(ctx, order)` or `Remove(ctx, id)`. A service names its writes
  after the business, so the signature tells one where a list of names
  would miss it. One that takes a slice of aggregates, such as
  `SaveAll(ctx, orders)`, writes each of them: the loop has moved into the
  Repository, and the transaction still commits them all. A method that
  takes a value, such as `Append(ctx, entry)`, records a fact beside the
  aggregate, and a Repository declared in `application` stores no
  aggregate, so neither counts.

  `tx/single-aggregate-per-within` holds the transaction; which of the
  three applies is the design's to decide.
- **Fan-out.** A use case commits once. Work that commits once for each
  of several items is one use case for each item, and it runs from a
  durable record of the items left, so that a run that stops part-way
  leaves the rest to be found and an item that fails leaves the others
  running. Where the record is decides the form:
  - the context's own state lists the items until each is handled, as with
    orders past their deadline: the use case reads the list with a query
    and ranges over what it returned, and committing one item takes it out
    of the list. The use case runs again, on a schedule or from a handler
    or task that is retried, and the next run lists what the last left;
  - the items exist only in what started the work, as with the items of
    one request or one event: the use case enqueues a task for each, or,
    when they follow from one aggregate's change, dispatches a Domain Event
    for each in that change's transaction, and a task handler or a must-run
    Event Handler calls the use case for one item.

  A loop that commits each item in turn stops at the first item that
  fails, and with items held in memory a crash loses the rest; written by
  hand it says nothing of where its record is.
  `tx/no-within-in-loop` reports it in application: in a loop the function
  writes, in one that hands each turn's transaction to other code as a
  function value, such as a worker pool's `Go`. A loop another function
  holds, which runs a function value it is passed once for each item, lies
  outside the rule. It takes a `range` over what a call that takes the ctx
  returned in the same function as the items a query listed, and leaves
  that loop alone. The rule aims at the loop over items held in memory and
  goes no further: that the call reads persisted state, that the commit
  takes the item out of the list, that the item's use case is idempotent,
  and that the use case runs again are the author's to hold.
  `ddd/handler-single-delegation` reports the loop in a handler. Before this
  item `tx/no-within-in-loop` sent the loop to the handler, where
  `ddd/handler-single-delegation` reported it (go-jimu/jimu#69); and it
  then held every such loop to a task for each item, which copied into the
  queue what the database already listed (go-jimu/jimu#72).
- **Shared components: `internal/pkg`.** It holds what the service's own
  packages reuse, which is what the name means in Go, and none of it makes
  a business decision: its names lie outside every context's ubiquitous
  language, it holds no business value, and only an engineer would ask to
  change it. Two of its directories have a meaning of their own, `runtime`
  and `clients`; every other package is one the service names, such as a
  clock the tests replace, decimal arithmetic, or the response helpers two
  transports share. The placing of code here is a convention, kept so that
  one directory answers one question, and no design principle asks for
  these names.
  - Layer rules look through these packages: a layer that imports one is
    held to what that package imports, followed for as long as the imports
    stay among them. So domain imports a clock or decimal arithmetic, and a
    domain or application package that imports a helper built on
    `net/http` is reported as if it imported `net/http` itself
    (`arch/pkg-shared`, in a full run). A package only outer layers import
    is free to use what they may.
  - A package here imports no context, runtime module, client, entry or
    contract of the service, and leaves fx to the runtime: it exports a
    constructor and a runtime module provides the value the process has
    one of, such as `fx.Provide(clock.NewSystem)`.
  - An interface declared here is no Port: a Port names another context or
    system and lives in `domain` or `application`. A call on such an
    interface may run inside `Within` because it does no IO, which holds
    only while its implementations stand beside it. A capability whose
    implementation needs a provider, such as a distributed lock or a
    sequence a store hands out, reaches another system, so each context
    that needs it declares a Port and adapts it in infrastructure.
    `arch/pkg-shared` reports a runtime module, a client or an adapter
    that returns such an interface.
  - It stays small, because a context split into its own service takes a
    copy of what it uses. A value a company chooses, such as a default
    page size, comes from configuration; the mechanism lives here.
  - Its generic code is not a Generic Subdomain. A subdomain that every
    business has, such as notification, has a language and decisions of
    its own and is a context.
  - v0.5.0 held `internal/pkg` to code domain may import and kept the
    runtime in `internal/jimu`. That narrowed a name every Go reader
    knows and left a client several contexts share without a home, so
    the service moved it into the runtime, which starts nothing of it
    (go-jimu/jimu#61). The earlier layout, in which the runtime filled
    `internal/pkg` and application was barred from all of it, made a
    service restate a clock as an Application interface that the
    transaction rules took for a Port (go-jimu/jimu#58); looking through
    the packages keeps what that change gained.
- **Runtime: `internal/pkg/runtime`.** It holds what lets business code run
  and makes no business decision: initialisation and composition of
  infrastructure (database, Kafka, Redis, telemetry, the connect server, an
  authentication interceptor) and capability components built on those
  (event bus, outbox, task, idempotency). These are mechanisms: what
  passes through them is the service's own, where a system reached
  through a client has a model of its own. Each top-level package exports
  a `Module` that an entry composes, and the root package composes what
  every service has and provides the instances of shared components and
  clients. It reaches a context only through what that context's module
  registers, and uses a message contract from another module, such as the
  identity contract its issuer publishes, directly; an RPC contract from
  another module belongs to the context that serves it from transport or
  calls it through a Port adapter in infrastructure. Domain and
  application import none of it; transport, infrastructure and other
  runtime modules may. It is the service's own code: `new` writes its
  first version, the service changes and extends it, and it follows the
  template, so a release of a component reaches a service through it.
- **Clients: `internal/pkg/clients/<system>`.** A client of a system that
  has a model of its own, such as a payment provider or a code host, which
  the adapters of several contexts use. It is a library that speaks that
  system's language: its wire types, its signing and token exchange, its
  calls. It exports a constructor, leaves fx to the runtime, which
  provides the one instance that holds the service's credential, and
  imports no context and no runtime module. It translates nothing: each
  context declares its Port, and its adapter in infrastructure maps the
  client's types to its own, as it would map a generated contract, while
  transport reads what the system sends. A name here, such as the
  provider's `Refund`, belongs to that system's language and may repeat a
  domain's. Two conditions lint cannot read decide whether code belongs
  here. The first is who owns the relationship to the system: when one
  context does and the others go through it, the client is that context's
  adapter and lives in its infrastructure. `arch/clients-shared` warns
  about a client a single context imports, which is the evidence lint
  has. The second is that it decides nothing for the business, such as
  when to refund. Database, cache and broker clients stay with the
  runtime modules that open them (`arch/provider-placement`).
- **Behaviour, not path.** A layer rule names a library for what using it
  does. `net/http` and `log/slog` hold values beside the code that does
  IO, and a service whose business is HTTP, or a secret that prints
  itself redacted, needs the values: `http.Header`, `http.Cookie`,
  `http.Request`, `http.Response` and the status and method constants;
  `slog.Value`, `slog.Attr` and `slog.LogValuer` with their constructors.
  Domain, application and the shared components use these, and the rules
  report the import when the file uses anything else of the package, such
  as `http.Client` or `slog.Info`. Every other library a rule names is
  named whole until a service shows the values it needs.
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
  - `arch/pkg-shared` holds the first test: a type of a shared component,
    outside `runtime` and `clients`, named as a domain type is reported,
    since domain may import it. The other tests have no check that reads
    them, so this document states them and the review of a service holds
    them. A list of the packages `internal/pkg` may hold would make each
    new one a reviewed act; it is left out while the name check shows
    whether agents need it.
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
  evidence that database leaves. With `database/sql` and pgx the table and
  its columns are in SQL text, which a repository may write in more than one
  way, and a rule that matched a Data Object to its table by one of them
  would pass the others unseen. So a Data Object or a statement that drifted
  from its table fails the context's integration test, which `add`
  generates, and table ownership is read from SQL and `go-sqlbuilder` calls
  (`schema/sql-cross-owner`) on both databases. A service that uses xorm
  declares the mapping in tags and `TableName()`, and rules read it there
  too. `docs/rules.md` names in `When` the rules that apply on one
  database alone (go-jimu/jimu#51).
- **Test code.** Test code is a `_test.go` file or a test support package:
  a package whose directory name ends in `test`, such as
  `internal/pkg/runtime/database/mysqltest`, `ordertest` or `net/http/httptest`,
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
  service one runtime module (such as `internal/pkg/runtime/actor`) verifies it,
  holds the one Go type for it and puts it in the context; transport reads
  it there and passes each context's own caller type in the command.

## Rule lifecycle

- `jimu lint` reviews code that AI agents write. A new rule, a new clause of
  a rule and a fix to one are admitted for an error agents have written,
  which a service they wrote shows or an issue reports
  ([architecture.md](architecture.md#feedback)). A probe written to get past
  a rule shows what Go allows and nothing of what agents write, so it
  admits nothing; an error that only a person makes and a deliberate way
  around a rule stay out too.
- A rule ships with the forms of the error it can tell precisely. The forms
  it would have to guess at neither hold it back nor call for more
  analysis: its `Checks` says where it stops, and a form that turns up in a
  service is a new clause.
- An error no check can tell precisely is taught. `explain` states the
  design that avoids it, and the code `new` and `add` generate, the guide
  `add` prints or `explain workflow` names that topic where the decision
  comes up. No finding leads an agent there, so it reads the topic only
  when something on its way points to it.
- A clean run says that the rules found none of the forms they read, and
  proves nothing about the rest. What a rule's `Checks` leaves outside is
  held by the review of the design and the code, which skips no part of a
  principle because lint passed.
- Severity is fixed per rule and is the only dimension: `error` fails lint,
  `warning` informs. An `error` rule ships once its false positives are
  fixed; a `warning` rule may be a heuristic whose known false positives
  its `docs/rules.md` row names, such as `schema/sql-cross-owner`. A
  service adopting a new or tightened rule records its existing findings
  as exemptions with a reason and `until`.
- A rule judges only what it recognises, so a recogniser reads what code
  does, such as the shape of a method or the signature of a call, before
  the name it carries: a handler is one by the method a `Bind` takes, a
  Repository write by what its method takes and returns, and a transaction
  is one also behind an interface restating `Within`, and a dispatch is one
  also as an interface method with the name and signature of
  `event.Dispatcher`'s. To restate is to repeat the name and the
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
  imports net/http (net/http) and uses http.Client. The domain model
  describes how a capability is reached instead of what the business
  needs, so a port is missing:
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

# Architecture

jimu is one binary with four commands. It embeds the service skeleton, the
rules and their explanations; a service pins jimu in its `go.mod`, so every
agent, developer and CI run of that service uses the same version. This
document is how jimu is built; what it asks of a service and why is
[principles.md](principles.md), and the rules are catalogued in
[rules.md](rules.md).

## Context

```mermaid
flowchart LR
    agent["Developer / Agent"] -- flags --> jimu
    subgraph jimu ["jimu (go tool, pinned in the service go.mod)"]
        direction TB
        new & add --> skeleton[(skeleton)]
        lint --> rules[(rules)]
        explain --> docs[(docs)]
    end
    jimu -- "new / add write" --> service["Service repository"]
    jimu -- "lint checks" --> service
    template["go-jimu/template"] -- "infrastructure carried into the skeleton,<br/>make follow checks it" --> jimu
    jimu -- "lint checks" --> template
    idl["IDL module<br/>(external contracts)"] -- "add --contract, lint read" --> jimu
    jimu -- "tidy, build, packages" --> gotool["go"]
    jimu -. "local contracts only" .-> buf["buf on PATH"]
```

- The template leads and the skeleton follows. The template's
  infrastructure (`cmd`, `internal/pkg/runtime`, configs, Makefile, CI) is where
  runtime code is written, tested and fixed first; a go-jimu/jimu issue then
  carries the change into the skeleton, so the skeleton with every capability
  renders that infrastructure. The reason is where the code can be proven:
  the template runs it against a real database and with its example contexts,
  and the skeleton holds only text. `make follow` checks it
  ([Following the template](#following-the-template)). The running binary
  still never reads the template: `new` and `add` render the embedded
  skeleton. The template's example contexts and Kubernetes manifests are its
  own and must pass `jimu lint`.
- The only configuration is the optional exemption file. The network is used
  only to ask the module proxy whether a go-jimu dependency was retracted or
  deprecated.

## Commands

| Command | Does |
|---|---|
| `go run github.com/go-jimu/jimu@latest new <module>` | Create a service from the skeleton on `--database mysql` (the default) or `postgresql`, with `--with outbox,idempotency,messaging,tasks`; `--owner @org/team` also writes `.github/CODEOWNERS` |
| `go tool jimu add context <name>` | Add a bounded context: write and read paths, one example test per layer |
| `go tool jimu add capability <capability> [--context <name>]` | Add `outbox`, `idempotency`, `messaging` or `tasks` to a service that lacks it, and with `--context` print how that context uses it |
| `go tool jimu lint ./...` | Check the service against the rules |
| `go tool jimu feedback [problem \| question \| idea \| praise]` | Print how to send that feedback to go-jimu/jimu as a GitHub issue: the title, the body with the environment filled in, and the `gh` commands |
| `go tool jimu explain [rule \| group \| document \| topic]` | List the documents, topics and rule groups; explain a rule, list a group, or print a principle document or one of its topics |

Upgrading jimu is a dependency PR in the service:
`go get -tool github.com/go-jimu/jimu@latest`, gated by `make verify`.

## Packages

All packages live under `internal/`: `cli`, `create`, `add`, `contract`,
`render`, `plan`, `skeleton`, `toolchain`, `lint` (the engine), `rules`,
`project`, `explain` (with the embedded documents), `feedback` and `usage`,
and `census`, a program of its own that `make census` runs.
`contract`
loads an external contract for `add --contract` with `go list`
(`go/packages`). `usage` marks the errors every command exits 2 on; every
package that reports one imports it, so the diagram leaves it out. The
arrows are the imports.

```mermaid
flowchart TD
    cli["internal/cli<br/>flags, output, exit codes"]
    cli --> create["create (new)"] & addc["add"] & lintc["lint"] & explainc["explain"] & feedbackc["feedback"]
    feedbackc --> project & skel
    cli -. "selectors, capability and database names, default base" .-> ruleset & skel & toolchain & project
    create --> render & plan & skel & project
    addc --> render & plan & skel & project & toolchain & contractp["contract<br/>external contracts, read with go list"]
    lintc --> project & ruleset["rules"]
    ruleset --> project & toolchain & skel
    explainc --> ruleset & docsfs[("docs/ embed")]
    ruleset -. "every ID has a doc (tested)" .-> docsfs
    skel[("skeleton/ embed<br/>base, capabilities, context")] --> project
    render["render<br/>text/template, gofmt"]
    plan["plan<br/>file operations, rollback"]
    project["project<br/>facts read from the repository"]
    toolchain["toolchain<br/>go, git, buf subprocesses"]
```

## new and add: plan first, then write

```mermaid
flowchart LR
    subgraph new
        n1[flags] --> n2[pick layers] --> n3[render Plan] --> n4["write<br/>refuse if dir exists"] --> n5["go mod tidy<br/>go build"] --> n6[report]
        n5 -. fail .-> n7[delete the directory]
    end
    subgraph add
        a1["project facts<br/>touched files committed"] --> a2["contract source<br/>local or --contract"] --> a3[render Plan] --> a4[write] --> a5["buf generate --path<br/>build entry + new context"] --> a6[report]
        a5 -. fail .-> a7[restore every touched file]
    end
```

`add` takes what it adds first: `add context <name>` or `add capability
<capability>`. Both follow the flow above; `add capability` has no contract
and builds the entry and `internal/pkg/runtime`.

- Both commands compute every change as a Plan first; `--dry-run` prints it.
- The generator only creates files, with two exceptions: inserting the
  context module into the entry `main.go` (located through the import path of
  `<module>/internal/pkg/runtime`), and appending to `schema.sql`. Each table `add`
  appends to `schema.sql` also gets a new patch,
  `patches/<NNNN>_create_<table>.sql` numbered after the highest patch
  there, that creates it, headed by `Intent`, `Compatibility` and
  `Reversal`, so the merge-base schema plus the patches still builds
  `schema.sql` and existing databases gain the table.
- `new --owner @org/team` writes `.github/CODEOWNERS` naming that team for
  `jimu.lint.json`, the `Makefile`, `.github/` and `migrations/`; without
  `--owner` no CODEOWNERS is written, since jimu cannot know the team.
- `add` refuses to run while the files it would modify have uncommitted
  changes, so an interrupted run is recoverable with git.
- `--cmd` picks the entry when there is more than one; with exactly one, it
  is chosen.
- `add` renders on the service's database, the project model's fact
  (`project.DatabaseOf`): the database of the contrib transaction adapter
  `go.mod` requires, else the one the directories under `migrations/` name.
  Its tables go to `migrations/<database>/schema.sql`, and other directories
  under `migrations/`, such as a second store's, are left alone. A service
  has one transactional database, so `add` takes no flag for it; when the service names
  none or two, `add` exits 2 and says what it read.
- `add capability` brings a capability to a service that grew into needing
  it. A capability is in the service when its package under `internal/pkg/runtime`
  exists. One that is missing is added as `new --with` renders it, together
  with the capabilities it implies: its package, its import, `Option` field
  and module in the entry's `main.go`, its section appended to the entry's
  `configs/<entry>/defaults.yml`, its tables appended to `schema.sql` with a
  patch `patches/<NNNN>_add_<capability>.sql`, and its modules through `go
  get`. One that is there is left as it is, since lint keeps its module,
  `Option` field and config section in step. A name the entry already uses,
  a config section or a table that already exists stops the run before
  anything is written.
- `add capability --context <name>` also prints the guide of that
  capability for that context: the files to create, the options to add to
  the context's `Module`, the rules that apply and the `explain` topics to
  read, with the context's own paths and names. The guide is text for the
  agent or developer to act on; `add` writes nothing inside a context that
  exists. The reason is who can know: what a context does with a capability
  depends on its events, use cases and payloads, which `add` could only
  guess from code a person wrote, while the capability's own package is the
  skeleton's and is the same in every service. On a service that already
  has the capability the run changes nothing and prints the guide alone, so
  the guide can be asked for again.

## Skeleton layers

Each capability is a layer that fills slots in the base; a capability not
chosen never appears, so nothing is pruned.

| Layer | Package | `main.go` module | `Option` field | Config section | `schema.sql` tables | Tests |
|---|:-:|:-:|:-:|:-:|:-:|:-:|
| base (connect, the database, inmem events) | ● | ● | ● | ● | | ● |
| `outbox` | ● | ● | ● | ● | ● | ● |
| `idempotency` | ● | ● | ● | ● | ● | ● |
| `messaging` (implies `outbox`) | ● | ● | ● | ● | ● | ● |
| `tasks` | ● | ● | ● | ● | | ● |
| context (`add`) | ● | ● | | | ● | ● |

A layer is a directory of `internal/skeleton`: `files/` holds the files it
creates, each a `text/template` named `<path>.tmpl` with `[[ ]]` delimiters;
`slots/<slot>.tmpl` holds what it adds to a slot the base opens (`go.require`,
`main.import`, `main.option`, `main.module`, `defaults`, `schema`). Rendering
fails when a layer fills a slot no file opens or two layers create one path,
and a golden txtar file per combination of capabilities on each database pins
the output.

A service's transactional database is MySQL with `database/sql` and
`go-sqlbuilder` or PostgreSQL with pgx, chosen by `new --database`. A database is a copy of the files that differ,
and no more: each layer keeps what both databases share in `files/` and
`slots/`, and gains a directory per database, laid out the same way, for the
rest.

```
base/files/                      the same on both databases
base/mysql/{files,slots}/        as the template's master has them
base/postgresql/{files,slots}/   as the template's postgresql branch has them
outbox/…  outbox/mysql/…  outbox/postgresql/…
context/…  context/mysql/…  context/postgresql/…
```

Rendering a layer takes its shared part and the part of the chosen database,
files and slot text alike; a path in both fails the render, as two layers
creating one path does. The line between them is the template's
`scripts/variants.sh`: a path it binds to the database has a copy per
database, whole even when it differs by one line, and every other path is
shared. No template names the database, and a test keeps both true: no file
is stored alike under `mysql/` and `postgresql/` of one layer, and no
template action names a database. The files that open slots (`go.mod`,
`cmd/server/main.go`, `configs/server/defaults.yml`,
`migrations/<database>/schema.sql`) are bound, so each database has its own
copy, and every copy opens the same slots. Of a capability with tables, the
package's main file, its `schema_integration_test.go` and the `schema` and
`go.require` slots are per database. Of the context layer, `do.go`, the
repositories, the integration test, `table.sql.tmpl` and `patch.sql.tmpl`
are: on PostgreSQL the Data Object carries `db` tags and no `TableName()`,
the repositories write SQL on the Executor of `DB.Session(ctx)` and scan with
`pgx.RowToAddrOfStructByName`, and the table name is quoted, since a context name
such as `order` is a reserved word. The Aggregate's `id`, a UUIDv7, is a
`uuid` column on PostgreSQL and `varchar(36)` on MySQL: `uuid` takes 16 bytes
where the text takes 37, compares byte for byte, so the key keeps its
creation order, and refuses a value that is no UUID, while pgx reads and
writes it as the `string` the Domain holds. Since a `uuid` parameter that is
no UUID fails the statement, the handler `add context` writes parses `id`
and answers `INVALID_ARGUMENT` before the read, on either database.

On PostgreSQL every connection of the pool starts its session in UTC, with
`idle-in-transaction-timeout` and `statement-timeout` from the `postgresql`
section of `defaults.yml`. Left to the server's defaults, a day computed in
SQL depends on the server's time zone, a use case that hangs with its
transaction open holds its row locks and holds back vacuum, and a statement
on a path without a deadline runs for as long as the server lets it.

A capability layer holds two more templates, which only `add capability`
renders: `guide.md.tmpl`, the guide for a context, and, when the layer has
tables, `patch.sql.tmpl`, the `Intent`, `Compatibility` and `Reversal`
header of the patch that creates them; both suit either database, so they
are shared. `add capability` renders the layer's `files/` and each of its
slots on its own, on the service's database, and puts the slot text where the
base's slot is: `new` and `add capability` write the same text.

`skeleton.Capabilities` is the registry: names in render order (`outbox`,
`idempotency`, `messaging`, `tasks`) and what each implies. `--with` takes
a comma-separated subset; an unknown name exits 2, and implied capabilities
are added. The registry also names each capability's package, by which
`add capability` finds it in a service. The packages keep the template's
names: `internal/pkg/runtime/outbox`, `idempotency`, `messagebus` and `task`; each table's `-- Owner:` is the
package that maps it. Each capability with a table tests that `schema.sql`
builds it as the contrib store's own schema does. Two layers cannot create
one path, so a file that several capabilities share lives in the base:
`internal/pkg/runtime/hostname.go`, the lease owner of `outbox` and `idempotency`,
is there, as in the template.

The base carries the schema checks every service runs in `make
integration`, in `internal/pkg/runtime/database/mysqltest` on MySQL and
`postgrestest` on PostgreSQL. On MySQL, `schema.sql` at the
merge-base with `SCHEMA_BASE` (CI passes the pull request's base branch;
the check skips without a merge-base), plus the text the patches gained
since, must build what `schema.sql` builds, table by table through `SHOW
CREATE TABLE`; patches only append. `information_schema` then confirms the
physical properties: InnoDB, `utf8mb4_unicode_ci` or `utf8mb4_0900_bin`, no
`FLOAT`, `DOUBLE`, `ENUM`, `SET`, `TIMESTAMP` or `DATETIME` columns, at most
16 indexes per table and 5 columns per index, and no foreign keys,
triggers, views, routines or events. On PostgreSQL the same rebuild is
compared table by table through the catalog (columns, constraints, indexes
and comments), and the catalog then confirms: logged tables, no `REAL`,
`DOUBLE PRECISION`, `MONEY`, `TIMESTAMP` without time zone, `TIME WITH TIME
ZONE`, `CHAR(n)`, `VARCHAR(n)` or enum columns, identity columns in place of
`SERIAL`, at most 16 indexes per table and 5 columns per index, and no
foreign keys, triggers, views or routines. Fixtures that break each check
keep the checks themselves honest.

The skeleton ships no deployment manifests; configuration is `defaults.yml`
overridden by environment variables or an external file. Its Makefile and CI
work for every combination: `make verify` (generate, test, vet, lint) and
`make integration` (only the `Test` functions declared in files behind
`//go:build integration`, found with grep and passed to `-run`, so unit
tests run once, in `make test`). `make
lint` runs `go tool jimu lint ./...`, so the jimu version `go.mod` pins checks
the service, then `$(GOLANGCI_LINT) run --allow-parallel-runners` (parallel
runs share golangci-lint's lock) with the skeleton's `.golangci.yml`, which carries the general Go checks jimu
leaves to golangci-lint: `forbidigo` (`uuid.New` and `uuid.NewString` give way
to `uuid.NewV7`), `depguard` (retired modules such as `github.com/pkg/errors`) and `gosec`
(`http.Server` timeouts). CI also runs `make vulncheck`, which is `go run
golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)`, so govulncheck
never enters `go.mod`. `GOLANGCI_LINT` defaults to `go run
github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)`,
which keeps golangci-lint out of `go.mod` but builds it on every run;
setting it to an installed binary skips the build.

## Contract recognition

A package is recognised as a contract by its generated-code header, then by
the proto package and services decoded from its embedded descriptor.
Third-party descriptors (`google.*`, `grpc.*`, `opentelemetry.*`) are not
contracts. A package with services is an RPC contract, one without is a
message contract. External contracts whose proto package does not follow
`<ctx>.<private|public|integration|task>.v1` are used in transport and
infrastructure, and in the context module that registers a handler serving
them.

## lint engine

```mermaid
flowchart LR
    m["0 Project model<br/>roles of packages and files<br/>capabilities, known symbols<br/>artifact facts"] --> p
    subgraph p ["1 Per package (parallel, cached)"]
        direction TB
        t1[import policy table]
        t2[symbol policy table]
        t3[tag policy table]
        t4[transaction regions, registered values]
        t5[custom analyzers]
    end
    p -- "diagnostics + facts" --> g["2 Global (full run only)<br/>repository-wide uniqueness<br/>cross-file consistency<br/>stale exemptions"]
    m -. "artifact facts" .-> g
    g --> o["3 Output<br/>exemptions, severity<br/>--json"]
```

Most candidate rules share a handful of shapes, so each shape is one
mechanism and a new rule is usually a table row plus test data.

| Mechanism | A rule is | Examples |
|---|---|---|
| Import policy | source role → target role or dependency category, own or other context | `arch/*` |
| Symbol policy | qualified symbol → allowed or denied roles | `message/publisher-placement`, `tx/app-transactor-only` |
| Tag policy | type predicate + tag key + pattern + role | `outbox/event-json-tags`, `ddd/no-infra-tags-in-domain` |
| Registered value | argument N of a call: a constant or a zero-argument call returning one, unique in the repository, optional format | `outbox/handler-name-unique`, `task/kind-unique-and-periodic` |
| Transaction region | call predicate inside `Within`/`DoWithin` callbacks, also those of an interface method restating `Transactor.Within` or `inbox.Inbox`'s, with a dispatch read also from an interface method restating `event.Dispatcher`'s, traced through the package with SSA, or counted per execution path (a call in a loop counts as many) | `tx/*` |
| Artifact join | one function over facts, never over source | `schema/*`, `config/*`, `proto/*` |
| Custom | a plain `go/analysis` analyzer | `ddd/no-stale-aggregate-reuse` |

Every rule carries metadata: ID (`group/name`),
kind (see [principles.md](principles.md#rule-kinds)), severity, cost (`syntax`, `types`, `ssa`, `artifacts`, `network`), the
capabilities or known symbols it needs, scope (`package` or `global`), its
doc (an `explain` section for design and style rules, a go doc target,
package and symbol, for contract rules) and its test data. A test checks
that every go doc target exists in the known-symbol index. jimu has no
`--fix`: findings are design decisions, not edits a tool makes safely.

- Rules are written against `go-jimu/components` v1 package paths. A service
  on an older major gets one `health/components-v1` error at `go.mod`, and
  every rule and rule clause keyed on component package paths stays
  inactive, since it would misread the older layout: the model drops the
  components capabilities, categorises no components package
  (`Model.Recognises`), and known components symbols match nothing.
- A rule that follows imports across packages reads them in the global
  phase from one fact per package, the imports of its production files
  (`arch/pkg-shared`, `arch/clients-shared`, `arch/program-boundary`): a
  per-package pass sees one package, and its cache entry is the package's
  own. So a layer is held to what a shared component of `internal/pkg`
  imports, and a package to the program that runs it, in a full run alone.
- An import policy reads what a file uses of a package that holds values
  beside code that does IO (`net/http`, `log/slog`; the list is
  `internal/project/values.go`): a file that uses the values alone imports
  a library without a category, and a diagnostic names the first other
  symbol it uses. A row that names such a package therefore needs types,
  and a package that fails to type-check is judged by its import path.
  The list grows by a package when a service shows the values it needs
  (go-jimu/jimu#61).
- The load mode is the union of the active rules' costs: syntax-only rules
  never type-check, and network or artifact rules alone parse no package;
  roles, SSA, shared SSA dataflow primitives (dominator back-edge pruning,
  `*ssa.Alloc` store redefinition kills, multi-hop value propagation, local
  indirect call resolution through function-value def-use and unexported
  same-package interfaces), function summaries and transaction regions are
  computed once per package and shared.
- A function summary is what the rules that follow a call into a
  same-package function find in its body, kept for the callers in other
  packages: the most Repository Saves one path runs, from the path counter
  `tx/single-aggregate-per-within` uses; the effects `outbox/markdone-tail`
  looks for; the calls `tx/no-external-io-in-within` reports; the context
  parameters a transaction opens on, a context `transaction.Detach` cut
  being none of them; the parameters the function changes; and the
  function-value parameters it runs once for each of several items, which
  `tx/no-within-in-loop` reads to find a loop that another function holds.
  One analysis
  feeds both uses, so code moved between a package and a package it imports
  keeps its diagnostics. A rule that reads a summary carries a fixture
  pair, the same code in the package and across packages, that holds it to
  this. Summaries are `go/analysis` object facts of exported functions,
  computed in dependency order.
- The analyzers that export facts also run on the service's own packages
  that the named packages import, directly or through other packages, and
  the patterns leave out; those packages get no diagnostics. So the facts a
  package's rules read are the same whichever packages the patterns name,
  and a run on some packages leaves in the cache what a full run reads.
- Results are cached in `os.UserCacheDir()/jimu` (`JIMU_CACHE` names
  another directory, `off` disables it) by jimu version, rule set, the
  per-package slice of the project model (module, capabilities, components
  v1 status, transaction adapter, generated-code root, context layout) and
  the hash of the package's files and its dependencies (module versions,
  dependency module paths and contract classifications of its imports).
  Each cache entry stores diagnostics, global-phase facts and exported
  `go/analysis` object/package facts, so a cached upstream package supplies
  its summaries to downstream packages without re-parsing source. The facts
  of a package the patterns leave out are cached on their own, by the fact
  analyzers and the package's hash, apart from the rule set.
  Non-Go artifacts (`schema.sql`, patches, `defaults.yml`, `.proto`,
  `README.md`) and unrelated packages' imports stay out of the per-package
  key, so editing them never invalidates Go package cache entries. A run
  lists packages first and parses and type-checks only those the cache
  misses, so an unchanged run reads no source and editing one package
  re-analyses it and its dependents. Packages that fail to load are never
  cached; entries unused for five days are deleted.
- A rule needing symbols the service never uses is inactive, so capability
  awareness needs no configuration. Components symbols are registered once in
  the known-symbol index.
- The service's database is a fact of the project model that `new`, `add`
  and the rules share, with no setting: the database of the contrib
  transaction adapter that `go.mod` requires or a package imports, else the
  one `migrations/<db>/` is named after. The `MySQL` and `PostgreSQL`
  capabilities come from it, and a rule names in `When` each capability it
  needs one of and, after "and", each it needs besides. A schema is read as
  its directory's database quotes: in `migrations/postgresql/`, `"name"`
  is an identifier and `$tag$` opens text. A rule that reads what xorm
  declares stays inactive on PostgreSQL, and the reason is in
  `docs/principles.md` (The database).
- Packages load with the `integration` build tag too; unknown build tags warn.
- A rule group that artifacts activate is silent when jimu finds none, and
  a missing schema reads like a schema that passed. So a full run on a
  service that has a database and no `migrations/<db>/schema.sql` warns on
  stderr, naming the rules that did not run and the layout they read. The
  layout has no setting: `add` appends to it, the skeleton's integration
  tests replay it and CODEOWNERS covers it, so a second location would be
  one more thing each of them reads. `explain schema-layout` says how an
  existing service adopts it (go-jimu/jimu#40, go-jimu/jimu#42).
- `--summary` prints one line per rule and directory (severity, rule,
  directory, count, first location) in place of the findings, errors before
  warnings, then design, contract and style rules, then by count; the
  exemption problems, the summary line and the exit code stay as they are.
  A first run on existing code reports one cause once per import or field,
  and the directory is the grouping every finding has. `--json` stays one
  entry per finding, so the two flags exclude each other (go-jimu/jimu#35).

| Run | Cross-package rules | Stale exemptions | Dependency health | Used by |
|---|:-:|:-:|:-:|---|
| Full: `./...` from the module root | ● | ● | ● | `make verify`, CI |
| Partial: some paths | | | | editor hooks; output says "partial run" |

## explain

A diagnostic names the direction of a change in one sentence. `explain
<rule>` gives the rest, in the order an agent needs it: why the design
asks for it, the question that decides the case, and the form that meets
the rule.

- A rule whose form a sentence leaves open shows it as code: the smallest
  compiling shape, in generic names, of what the rule accepts. The first
  three issues from a service each asked for that form (go-jimu/jimu#57,
  #58, #59); the sections they read held the reason alone.
- `workflow` says where code outside a context's layers goes, before it is
  written. `new` writes `internal/pkg/runtime` and the contexts and leaves
  the rest of `internal/pkg` to the service: a generated package there
  would be a place waiting to be filled, and an agent that has a shared
  component or a client would otherwise learn where it goes only from a
  finding, after it had restated the code as an interface in a layer.
- A section holds what an agent would otherwise get wrong, and leaves out
  what it already knows or reads from the service: a general Go or DDD
  fact, a command's own output, a directory listing. This is a test for
  each sentence in review. It replaces a cap of five sentences a section,
  prose only, and 6,000 words in all, which kept the documents free of
  padding and also of the forms: under it a section gave up its example,
  and later its pointer to the one topic that had one, to make room for a
  new rule.
- Tests hold what a reader relies on: one section per design and style
  rule and none for a contract rule, a target stated without negation, and
  section names that are unique.

## Exemptions

One file, `jimu.lint.json`; no inline `//jimu:ignore`, which an agent adds
too easily and a reviewer sees too rarely.

```json
{
  "exemptions": [
    {
      "rule": "tx/single-aggregate-per-within",
      "scope": "internal/business/order/application/checkout.go:Application.Checkout",
      "count": 1,
      "reason": "Legacy flow; split tracked in acme/order#12.",
      "until": "2027-06-30"
    }
  ]
}
```

- An exemption is how a service lives with a finding it takes for wrong:
  the code stays in the form the design asks for, the entry's reason names
  the issue sent with `feedback`, and the full run that follows the
  corrected rule fails on the entry, which now matches nothing, so the
  service finds and deletes it. Code reshaped to quiet a rule has no such
  way back: nothing marks it, and a corrected rule leaves it reshaped
  (go-jimu/jimu#58, where an interface restated to pass one rule was
  reported by another). So `explain workflow` sends a disputed finding to
  an exemption.
- Scope is a package, a file, a symbol or `table:<name>`. Two entries for
  the same rule cannot have duplicate or overlapping scopes (for example a
  package and a file inside it). More hits than `count` fail so new
  violations in the same scope are not absorbed, and fewer hits than
  `count` also fail in a full run so `count` tightens as violations are
  fixed.
- A full run prints how many exemptions applied and fails on an entry that no
  longer matches anything.
- After `until`, a PR touching the scope fails; other PRs warn. With
  `CI=true` and no merge-base to list the changed files, an expired entry
  is an environment error (exit 2) instead.
- `contract/*` rules cannot be exempted: a PR merged on an exemption leaves an
  entry that matches nothing and blocks every later PR. Breaking a contract
  means a new package version (`v2`).
- CI and CODEOWNERS (written by `new --owner`, covering this file, the
  Makefile, workflows and migrations) are the boundary; editor hooks only
  prevent accidents.

## Feedback

`feedback` closes the loop from a service back to jimu: a problem, a
question, an idea or praise becomes an issue on go-jimu/jimu.

- The kind follows what the caller makes of a finding. A finding it
  accepts, it fixes. A finding it takes for wrong is a `problem`. A finding
  it accepts without knowing the form that satisfies the rule is a
  `question`: the first three issues from a service each ended by asking
  `explain` for the recommended form, and each had to call itself a false
  positive to be filed (go-jimu/jimu#57, #58, #59). A question is answered
  in `explain` or the skeleton, a problem in a rule, so they are counted
  apart.
- A `problem` and a `question` also ask how the caller got past the
  finding and what led to the code it reports. A service that restates an
  interface, moves code or records an exemption to quiet a rule leaves no
  trace otherwise, and the rule that pushed it there is seldom the one that
  reports: in #58 `arch/layer-direction` kept application from a clock, the
  service restated it as an interface, and `tx/no-external-io-in-within`
  reported that.

- jimu prints and the caller sends. The caller is mostly an agent, which
  has `gh` and the person's consent to ask for; jimu has neither, takes no
  GitHub client into every service's module graph, and uses the network for
  the module proxy alone. So `feedback <kind>` prints a guide: search for an
  existing issue, the title `feedback(<kind>): <summary>`, the body to fill
  in, and the `gh issue create` command.
- The body's sections depend on the kind, and its `Environment` section is
  filled in from what jimu can read: its own version, the Go version and
  platform, and in a service the `components` version and the capabilities
  present. One format keeps the issues comparable.
- The service stays private. The environment leaves out the module path,
  and the guide tells the caller to describe the case in generic names, to
  leave out source, names and secrets of the service, and to create the
  issue once the person it works for agrees.
- Without a kind it lists the kinds. `--json` gives the kind, repository,
  title, body and guide as one object.

### Census

Feedback carries what a caller chose to say. `make census` reads the rest
from the services themselves: it runs the released jimu `BASE` and the
working tree over each service in `SERVICES`, and prints per service the
findings that appeared and those that went, by rule, and the entries of
its `jimu.lint.json` with their reasons.

- It answers what an issue cannot: whether a change fixed the service that
  reported it, what a new rule reports on code written without it, and
  which findings a service lives with. An exemption's `reason` is feedback
  the service already wrote.
- It runs before a release, over the template and every service at hand.
  A finding that appeared is expected, the service's next upgrade, or a
  defect of the change; the pull request says which. One service is one
  style, so a rule drawn from one service is held against the others
  before it is released.
- The services are local checkouts and the report stays on the machine:
  `SERVICES` is given on the command line, and nothing of it enters the
  repository or the pull request beyond counts by rule.
- After a release the template moves to it in a change of its own, so the
  code the skeleton follows is held to the current rules.

## Dependency health

```mermaid
flowchart LR
    c["components / contrib<br/>release a fix and<br/>retract the bad versions"] --> proxy[module proxy]
    r["go list -m -u -json"] -- query --> proxy
    r --> crit["[critical] retraction<br/>health/retracted-deps:<br/>every full run fails"]
    r --> other["other retraction<br/>health/retracted-deps when the change touches go.mod,<br/>health/stale-deps warns otherwise"]
    r --> dep["Deprecated<br/>health/stale-deps warns"]
    j["jimu<br/>releases"] --> proxy
    r --> newer["newer jimu release<br/>health/stale-deps warns"]
```

- The rationale and a `go get` command come with the finding.
- A release of jimu reaches a service through the same query: when
  `go.mod` pins a jimu older than the newest release of its major,
  `health/stale-deps` warns with that version, `go get` and `go tool jimu
  lint ./...`. The finding names jimu's own command and no `make` target,
  since a service `new` did not generate has its own. A newer jimu has the
  current rules, so `lint` passing on it is what the upgrade has to show;
  a newer components or contrib module changes what runs, which `lint`
  cannot judge, so those warn on a retraction or deprecation alone
  (go-jimu/jimu#46).
- A finding about jimu itself, a newer release or a retraction, ends with
  `See go tool jimu explain upgrading-jimu`, a section of `workflow`, in
  place of the rule's go doc target: no component's go doc says how a
  service moves to another jimu. `rules.Finding.See` carries it.
- Both rules share one proxy query per run; partial runs never touch the
  network.
- A proxy jimu cannot ask is an environment problem, like the missing
  merge-base of `contract/breaking`: `GOPROXY=off` skips both rules with a
  notice; an unreachable proxy does the same locally, with the advice to
  set `GOPROXY=off` offline, and is one environment error (exit 2) per run
  when `CI=true`, with the advice to make the proxy reachable.
- Unknown changed files are an environment problem too: when git cannot
  list the files a change touches (a shallow clone without the base, no
  `--base`), whether a retraction fails is undecided. With `CI=true` and a
  retraction that a change to `go.mod` would fail, `health/retracted-deps`
  is an environment error (exit 2) asking for the base to be fetched;
  locally the retraction is a `health/stale-deps` warning.
- Vulnerabilities go to the Go vulnerability database; the skeleton's CI runs
  `go run golang.org/x/vuln/cmd/govulncheck@<version>`.

## Output contract

- stdout: the result (files written, places to fill in, the next command;
  for `lint`, its findings and summary).
- stderr: diagnostics about the run, such as load errors, unknown build
  tags and the rules a missing schema leaves inactive. `--json` makes both structured.
- Exit codes: 0 success, 1 violation or failed verification, 2 usage or
  environment error (unknown command, missing or old `buf`, contracts
  that do not compile, and under `CI=true` no merge-base, an unreachable
  module proxy, or unknown changed files with a retracted go-jimu
  dependency). An environment error in one `lint` rule that runs an
  external tool or the network (`contract/breaking`, the `health` rules)
  stops only that rule: `lint` still prints every other rule's findings and
  the summary on stdout, then the environment error on stderr, and exits 2.
- No prompts; existing files are never overwritten.
- jimu writes no agent instruction file (`AGENTS.md`, `CLAUDE.md`); a
  service owns its own. The workflow (scaffold with `new`/`add`, `make
  verify` is done, `explain` before a judgment call) is the
  `jimu explain workflow` topic, and `new` names it in its next steps.
- jimu is the one source for how a go-jimu service is written in Go: the
  skeleton shows it, `lint` checks it and `explain` teaches it, all at the
  version the service's `go.mod` pins. An agent product such as
  ddd-expert's House Style is installed once for every service and follows
  no service's version, so it holds none of this: it leads an agent to
  `new` and `explain workflow`, maps the items of a design to `add` and the
  judgment topics, and keeps what jimu cannot check and no release changes,
  such as MySQL access paths. It reads jimu's commands, capability names
  and topic names only, and jimu knows nothing of it beyond the vocabulary
  (Principles, Ports and contracts). Go guidance found missing there is
  added here (go-jimu/jimu#15).

## Dependencies

jimu lands in every service's module graph, so its dependencies are limited
to the standard library, `golang.org/x/tools`, `golang.org/x/mod`,
`google.golang.org/protobuf` and `go.yaml.in/yaml/v3` (the last two are
already in every service). Nothing gates the count in CI: the extra
modules never reach a service's binary, and a dependency that needs a newer
Go only raises the service's `go` directive, which the Go toolchain resolves
on its own.
SQL is checked lexically; physical schema properties are checked against a
real MySQL or PostgreSQL through its catalog in the skeleton's integration tests.

## Quality gates

| Gate | Checks |
|---|---|
| Rule tests | `analysistest` cases for and against every rule, on a fixture module the rule is active on |
| Rule mutations | every rule reports its mutations of the baseline service, alone ([Rule mutations](#rule-mutations)) |
| Golden | `new` output for every capability combination on each database, stored as txtar |
| End to end | on each database, `new` without capabilities and with every capability → `go build`, `go vet`, `go tool jimu lint` with no findings |
| add | on each database, `new` with every capability → `add context` (local proto) and `add context --contract` against a test IDL module → the same checks; `add context` exit codes on a service that does not build and on an unsupported contract; `new` without capabilities → `add capability` for each capability → the same checks; a golden file per context and per capability on each database pins what `add` writes and the guide |
| Census | `make census BASE=<version> SERVICES="<dir> ..."`: the findings of the working tree against those of a released jimu on real services, before a release ([Census](#census)) |
| Follow | `make follow`: the skeleton with every capability on each database against the template commits `TEMPLATE_REF` (MySQL) and `TEMPLATE_REF_POSTGRESQL` pin, on every pull request; daily against the template's `master` and `postgresql` branches |
| Cross-repository | template CI runs `go tool jimu lint` and the service gates on the code the skeleton follows: `make verify` (golangci-lint included), `make integration` against a real MySQL or PostgreSQL (testcontainers) on each branch, and `make vulncheck` |

The `new` and `add` gates of `make e2e` have a budget of one minute with a
warm module and build cache: they run no tests of the generated services, no
containers, no golangci-lint and no govulncheck. The service gates belong
to the template's CI, which runs them on the infrastructure the skeleton
follows, and only there; a service check that does not fit the minute moves
there, not into a slower jimu job. The rule mutations run in the same job
outside that budget: they test jimu's rules, so no other repository can run
them, and they grow by about a second with each mutation.

### Rule mutations

A rule test runs one analyzer on a fixture its author wrote for it. It
shows that the analyzer recognises each shape of the violation, and nothing
about the service: whether code that obeys every other rule can contain the
violation, whether the rule is active there, and whether a second rule
reports the same line. `TestMutationsBreakOnlyTheirRule` answers those on
the baseline service: `new` on MySQL with every capability, then `add context order`
and `add context billing --contract`, which builds and has no findings.

A mutation is a git patch to the baseline,
`internal/cli/testdata/mutations/<group>/<rule>/<case>.patch`, one for each
diagnostic a rule can give. Variants of one diagnostic stay in the rule's
fixture. The test applies the patch, runs every rule and requires that:

- the service still loads, so the violation is code that compiles;
- the rule reports a message matching the patch's `want: <regexp>` line;
- no other rule reports, except those the patch names in
  `also: <rule> <reason>` lines, each of which must report.

A patch may make a legal rewrite before its violation, such as opening the
transaction through an interface that restates `Transactor.Within`, or
binding a handler through a typed `Bind`. It shows that the rule still
reports where its recogniser has the least to read; a rule that goes quiet
there has a defect that the other patches cannot show, since each of them
starts from the shape the generators write.

An `also:` line records an overlap that no rewrite of the patch removes; it
is a statement about the rule set, and the reason says why two rules read
the same change. A diagnostic that no legal service can reach has no patch
and is a defect of the rule: remove the clause or correct what it matches.

`TestEveryRuleHasAMutation` runs in `make verify` and requires a patch for
every registered rule, or an entry in `unmutated` with the reason a
mutation cannot reach it: `contract/breaking` compares two commits,
`health/retracted-deps` and `health/stale-deps` read the module proxy, and
`health/components-v1` reports a service on which the other rules are
inactive.

To write a patch, keep the baseline with
`JIMU_E2E=1 JIMU_BASELINE=<new dir> go test -run TestMutationsBreakOnlyTheirRule ./internal/cli/`,
change it until `go tool jimu lint ./...` there reports the one rule, and
save `git diff` under the header lines.

### Following the template

The template has two variants: `master` on MySQL and the `postgresql` branch
on PostgreSQL, two trees with the same paths that its `scripts/variants.sh`
holds identical outside the files bound to the database.
`TestSkeletonFollowsTemplate` renders the skeleton with every capability as
`github.com/go-jimu/template`, on the database a checkout runs on, and
compares it with that checkout; the shared files being one copy here keep
the two renderings in step, as `scripts/variants.sh` keeps the two branches:

| Generated file | Must hold |
|---|---|
| `go.mod` | the same `go` directive, and every module the skeleton requires, jimu aside, at the template's version |
| `cmd/server/main.go`, `configs/server/defaults.yml`, `migrations/<database>/schema.sql` | the template only adds lines (its contexts' imports, modules and tables); the placeholder topic is exempt, since the template lists its own |
| every other file | byte for byte the template's |

Every file under the template's `internal/pkg/runtime` must also come from the
skeleton. `make follow` fetches the commits the Makefile pins,
`TEMPLATE_REF` on `master` and `TEMPLATE_REF_POSTGRESQL` on `postgresql`,
and compares once per database, so a merge to the template never breaks a
jimu pull request; the change that carries a template fix into the skeleton
bumps both pins to the commits it carries. `make follow
TEMPLATE_DIR="../template ..."` checks local checkouts instead, each on the
database its `go.mod` and `migrations/` name, as `add` reads a service's, so
a checkout of one branch checks that database alone. The `Follow` workflow
runs the same check daily against the tips of `master` and `postgresql`: its
failure is the notice that the template moved and the skeleton has not
followed. The check needs the network, so `make verify` leaves it out.

## Out of scope

`add` for event handlers, message handlers, tasks or use cases, and any
edit inside a context that exists: they change code a person wrote, so
`add capability --context` prints a guide instead; `jimu update`; releases, patch application and deployment manifests; IDL
repository scaffolding; semantic rules (invariant ownership, ubiquitous
language, authorization placement); how code uses goroutines; general Go
checks golangci-lint offers (the skeleton's `.golangci.yml` carries them).

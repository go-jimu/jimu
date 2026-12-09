# Architecture

jimu is one binary with four commands. It embeds the service skeleton, the
rules and their explanations; a service pins jimu in its `go.mod`, so every
agent, developer and CI run of that service uses the same version. Decisions
and their reasons are logged in go-jimu/jimu#1; candidate rules come from
go-jimu/jimu#2 and are tracked in [rules.md](rules.md).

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
    jimu -- "new generates infrastructure,<br/>lint checks examples" --> template["go-jimu/template"]
    idl["IDL module<br/>(external contracts)"] -- "add --contract, lint read" --> jimu
    jimu -- "tidy, build, packages" --> gotool["go"]
    jimu -. "local contracts only" .-> buf["buf on PATH"]
```

- jimu never reads the template. The template's infrastructure (`cmd`,
  `internal/pkg`, configs, Makefile, CI) is the output of `jimu new` with
  every capability; template CI regenerates it and fails on a diff. Its
  example contexts and Kubernetes manifests are hand-written on top.
- The only configuration is the optional exemption file. The network is used
  only to ask the module proxy whether a dependency was retracted.

## Commands

| Command | Does |
|---|---|
| `go run github.com/go-jimu/jimu@latest new <module>` | Create a service from the skeleton, with `--with outbox,idempotency,messaging,tasks` |
| `go tool jimu add <name>` | Add a bounded context: write and read paths, one example test per layer |
| `go tool jimu lint ./...` | Check the service against the rules |
| `go tool jimu explain [rule \| group \| document \| topic]` | List the documents, topics and rule groups; explain a rule, list a group, or print a principle document or one of its topics |

Upgrading jimu is a dependency PR in the service:
`go get -tool github.com/go-jimu/jimu@latest`, gated by `make verify`.

## Packages

All packages live under `internal/`: `cli`, `create`, `add`, `contract`,
`render`, `plan`, `skeleton`, `toolchain`, `lint` (the engine), `rules`,
`project`, `explain` (with the embedded documents) and `usage`. `contract`
loads an external contract for `add --contract` with `go list`
(`go/packages`). `usage` marks the errors every command exits 2 on; every
package that reports one imports it, so the diagram leaves it out. The
arrows are the imports.

```mermaid
flowchart TD
    cli["internal/cli<br/>flags, output, exit codes"]
    cli --> create["create (new)"] & addc["add"] & lintc["lint"] & explainc["explain"]
    cli -. "selectors, capability names, default base" .-> ruleset & skel & toolchain
    create --> render & plan & skel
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

- Both commands compute every change as a Plan first; `--dry-run` prints it.
- The generator only creates files, with two exceptions: inserting the
  context module into the entry `main.go` (located through the import path of
  `<module>/internal/pkg`), and appending to `schema.sql`.
- `add` refuses to run while the files it would modify have uncommitted
  changes, so an interrupted run is recoverable with git.
- `--cmd` and `--db` pick the entry and the database when there is more than
  one; with exactly one, it is chosen.

## Skeleton layers

Each capability is a layer that fills slots in the base; a capability not
chosen never appears, so nothing is pruned.

| Layer | Package | `main.go` module | `Option` field | Config section | `schema.sql` tables | Tests |
|---|:-:|:-:|:-:|:-:|:-:|:-:|
| base (connect, MySQL, inmem events) | ● | ● | ● | ● | | ● |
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
and a golden txtar file per combination pins the output.

`skeleton.Capabilities` is the registry: names in render order (`outbox`,
`idempotency`, `messaging`, `tasks`) and what each implies. `--with` takes
a comma-separated subset; an unknown name exits 2, and implied capabilities
are added. The packages keep the template's names: `internal/pkg/outbox`,
`idempotency`, `messagebus` and `task`; each table's `-- Owner:` is the
package that maps it. Each capability with a table tests that `schema.sql`
builds it as the contrib store's own schema does.

The base carries the schema checks every service runs in `make
integration` (`internal/pkg/database/mysqltest`): `schema.sql` at the
merge-base with `SCHEMA_BASE` (CI passes the pull request's base branch;
the check skips without a merge-base), plus the text the patches gained
since, must build what `schema.sql` builds, table by table through `SHOW
CREATE TABLE`; patches only append. `information_schema` then confirms the
physical properties: InnoDB, `utf8mb4_unicode_ci` or `utf8mb4_0900_bin`, no
`FLOAT`, `DOUBLE`, `ENUM`, `SET`, `TIMESTAMP` or `DATETIME` columns, at most
16 indexes per table and 5 columns per index, and no foreign keys,
triggers, views, routines or events. Fixtures that break each check keep
the checks themselves honest.

The skeleton ships no deployment manifests; configuration is `defaults.yml`
overridden by environment variables or an external file. Its Makefile and CI
work for every combination: `make verify` (generate, test, vet, lint) and
`make integration` (only the `Test` functions declared in files behind
`//go:build integration`, found with grep and passed to `-run`, so unit
tests run once, in `make test`). `make
lint` is `go tool jimu lint ./...`, so the jimu version `go.mod` pins checks
the service. CI also runs `make vulncheck`, which is `go run
golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)`, so govulncheck
never enters `go.mod`.

## Contract placement

Decided per contract, not per service: a contract only this repository uses
lives in local `proto/`; one other repositories use lives in an IDL
repository, and the service depends on the Go module its CI generates.
`public`/`private` describe audience and compatibility, not location.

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
    g --> o["3 Output<br/>exemptions, severity<br/>--fix, --json"]
```

Every rule enforces a Domain-Driven Design principle: layer
responsibility, aggregate and transaction boundaries, bounded-context
isolation, Ports and their adapters. A rule's scope follows from what
each layer is for, and its explain doc names the principle. Vocabulary
follows ddd-expert: a Domain-owned Port lives in `domain`, an Application
Port (named with the `Port` suffix) in `application`, and each is
implemented by a Port adapter in `infrastructure`. Contracts and clients are
judged by layer, never by file name: other contexts' contracts and external
clients belong anywhere in infrastructure and never in domain or
application; transport serves only its own context's contracts.

Most candidate rules share a handful of shapes, so each shape is one
mechanism and a new rule is usually a table row plus test data.

| Mechanism | A rule is | Examples |
|---|---|---|
| Import policy | source role → target role or dependency category, own or other context | `arch/*` |
| Symbol policy | qualified symbol → allowed or denied roles | `message/publisher-placement`, `ddd/uuid-v7-only` |
| Tag policy | type predicate + tag key + pattern + role | `outbox/event-json-tags`, `xorm/quoted-column-tag` |
| Registered value | argument N of a call: constant, unique in the repository, optional format | `outbox/handler-name-unique`, `task/kind-unique-and-periodic` |
| Transaction region | call predicate inside `Within`/`DoWithin` callbacks, traced through the package with SSA | `tx/*` |
| Artifact join | one function over facts, never over source | `schema/*`, `config/*`, `proto/*` |
| Custom | a plain `go/analysis` analyzer | `ddd/no-stale-aggregate-reuse` |

Every rule carries metadata: ID (`group/name`) and deprecated aliases,
severity, cost (`syntax`, `types`, `ssa`, `artifacts`, `network`), the
capabilities or known symbols it needs, scope (`package` or `global`),
whether it has a safe fix, its doc and its test data.

- Severity is fixed per rule and is the only dimension: `error` fails lint,
  `warning` informs. A rule ships once its false positives are fixed; a
  service adopting a new or tightened rule (at least a minor version)
  records its existing findings as exemptions with a reason and `until`.
- IDs are a public contract and are never removed. A renamed rule keeps its
  old ID as an alias: `--rules`, `explain` and `jimu.lint.json` accept it
  and print a notice naming the current ID.
- The load mode is the union of the active rules' costs: syntax-only rules
  never type-check, and network or artifact rules alone parse no package;
  roles, SSA and transaction regions are computed once per package and
  shared.
- Results are cached in `os.UserCacheDir()/jimu` (`JIMU_CACHE` names
  another directory, `off` disables it) by jimu version, rule set, project
  model and the hash of the package's files and its dependencies (module
  versions outside the service). A run lists packages first and parses and
  type-checks only those the cache misses, so an unchanged run reads no
  source and editing one package re-analyses it and its dependents.
  Packages that fail to load are never cached; entries unused for five days
  are deleted. `lint --fix` bypasses the cache, which holds no fixes.
- A rule needing symbols the service never uses is inactive, so capability
  awareness needs no configuration. Components symbols are registered once in
  the known-symbol index.
- Packages load with the `integration` build tag too; unknown build tags warn.

| Run | Cross-package rules | Stale exemptions | Dependency health | Used by |
|---|:-:|:-:|:-:|---|
| Full: `./...` from the module root | ● | ● | ● | `make verify`, CI |
| Partial: some paths | | | | editor hooks; output says "partial run" |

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

- Scope is a package, a file, a symbol or `table:<name>`. More hits than
  `count` fail, so new violations in the same scope are not absorbed.
- A full run prints how many exemptions applied and fails on an entry that no
  longer matches anything.
- After `until`, a PR touching the scope fails; other PRs warn. With
  `CI=true` and no merge-base to list the changed files, an expired entry
  is an environment error (exit 2) instead.
- `contract/*` rules cannot be exempted: a PR merged on an exemption leaves an
  entry that matches nothing and blocks every later PR. Breaking a contract
  means a new package version (`v2`).
- CI and CODEOWNERS (covering this file, the Makefile and workflows) are the
  boundary; `.claude/settings.json` and editor hooks only prevent accidents.

## Dependency health

```mermaid
flowchart LR
    c["components / contrib<br/>release a fix and<br/>retract the bad versions"] --> proxy[module proxy]
    r["go list -m -u -json"] -- query --> proxy
    r --> crit["[critical] retraction<br/>every PR fails"]
    r --> other["other retraction<br/>PRs changing go.mod fail,<br/>others warn"]
    r --> dep["Deprecated<br/>warning"]
```

- The rationale and a `go get` command come with the failure.
- `GOPROXY=off` skips the check; an unreachable proxy warns locally and fails
  when `CI=true`; partial runs never touch the network.
- Vulnerabilities go to the Go vulnerability database; the skeleton's CI runs
  `go run golang.org/x/vuln/cmd/govulncheck@<version>`.

## Output contract

- stdout: the result (files written, places to fill in, the next command;
  for `lint`, its findings and summary).
- stderr: diagnostics about the run, such as load errors and unknown build
  tags. `--json` makes both structured.
- Exit codes: 0 success, 1 violation or failed verification, 2 usage or
  environment error (unknown command, missing or old `buf`, contracts
  that do not compile, no merge-base under `CI=true`).
- No prompts; existing files are never overwritten.
- jimu writes no agent instruction file (`AGENTS.md`, `CLAUDE.md`); a
  service owns its own. The workflow (scaffold with `new`/`add`, `make
  verify` is done, `explain` before a judgment call) is the
  `jimu explain workflow` topic, and `new` names it in its next steps.

## Guiding wording

Diagnostics, `explain` documents and command output are read by agents,
which act on the words they see. A violation is a symptom: it shows an
abstraction that does not fit the design. Every message leads from the
symptom to the design problem and from there to a design change, so the
agent fixes the model rather than moving code until the rule goes quiet.
Each step is stated as the target; a prohibition names the unwanted
behaviour and makes it more available.

- A diagnostic reads: rule ID, position, then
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
  Name the capability as a Domain-owned Port in business terms (such as
  PaymentStatus), implement it with a Port adapter or repository in
  infrastructure, and inject it. See go tool jimu explain arch/domain-denylist.`
- `explain` teaches design through a handful of principle documents, one
  per DDD principle (layers and dependency direction, aggregates,
  transactions and consistency, events and async reliability, contracts and
  context boundaries, persistence and schema, runtime), plus `workflow`.
  Judgment topics are sections of the principle they belong to, and their
  names (`aggregate-boundaries`, `ports`, ...) print that section.
  Each rule is a short section of one document: the misfit signal, the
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
- Engineering rules are the exception to the design chain: rules with no
  domain abstraction behind them (tooling, security, hygiene,
  serialization) are marked `Engineering` in the registry. Their
  diagnostics read found → target → change, and their sections state the
  target and its reason.
- Tests check every registered rule's message and document against this
  shape.

## Dependencies

jimu lands in every service's module graph, so its dependencies are limited
to the standard library, `golang.org/x/tools`, `golang.org/x/mod`,
`google.golang.org/protobuf` and `go.yaml.in/yaml/v3` (the last two are
already in every service). CI (`make budget`) adds jimu as a tool to a
checkout of the template, counts the modules that brings into its `go.mod`
and fails over budget (three today: `x/mod`, `x/sync`, `x/tools`); it also
fails when jimu's `go` directive, the service's after the upgrade, or a
module jimu requires (`x/tools` among them) needs a newer Go than services
support (1.26).
SQL is checked lexically; physical schema properties are checked against a
real MySQL through `information_schema` in the skeleton's integration tests.

## Quality gates

| Gate | Checks |
|---|---|
| Rule tests | `analysistest` cases for and against every rule |
| Golden | `new` output for every capability combination, stored as txtar |
| End to end | every combination: `new` → `make verify` → `make integration` |
| add | `new` → `add` → verify; `add --contract` against a test IDL module |
| Cross-repository | template CI regenerates its infrastructure and runs `go tool jimu lint` |

## Out of scope

`add` for event handlers, message handlers, tasks, use cases or capabilities;
`jimu update`; releases, patch application and deployment manifests; IDL
repository scaffolding; semantic rules (invariant ownership, ubiquitous
language, authorization placement).

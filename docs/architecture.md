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
  infrastructure (`cmd`, `internal/pkg`, configs, Makefile, CI) is where
  runtime code is written, tested and fixed first; a go-jimu/jimu issue then
  carries the change into the skeleton, so the skeleton with every capability
  renders that infrastructure. The reason is where the code can be proven:
  the template runs it against a real MySQL and with its example contexts,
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
| `go run github.com/go-jimu/jimu@latest new <module>` | Create a service from the skeleton, with `--with outbox,idempotency,messaging,tasks`; `--owner @org/team` also writes `.github/CODEOWNERS` |
| `go tool jimu add context <name>` | Add a bounded context: write and read paths, one example test per layer |
| `go tool jimu add capability <capability> [--context <name>]` | Add `outbox`, `idempotency`, `messaging` or `tasks` to a service that lacks it, and with `--context` print how that context uses it |
| `go tool jimu lint ./...` | Check the service against the rules |
| `go tool jimu feedback [problem \| idea \| praise]` | Print how to send that feedback to go-jimu/jimu as a GitHub issue: the title, the body with the environment filled in, and the `gh` commands |
| `go tool jimu explain [rule \| group \| document \| topic]` | List the documents, topics and rule groups; explain a rule, list a group, or print a principle document or one of its topics |

Upgrading jimu is a dependency PR in the service:
`go get -tool github.com/go-jimu/jimu@latest`, gated by `make verify`.

## Packages

All packages live under `internal/`: `cli`, `create`, `add`, `contract`,
`render`, `plan`, `skeleton`, `toolchain`, `lint` (the engine), `rules`,
`project`, `explain` (with the embedded documents), `feedback` and `usage`.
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

`add` takes what it adds first: `add context <name>` or `add capability
<capability>`. Both follow the flow above; `add capability` has no contract
and builds the entry and `internal/pkg`.

- Both commands compute every change as a Plan first; `--dry-run` prints it.
- The generator only creates files, with two exceptions: inserting the
  context module into the entry `main.go` (located through the import path of
  `<module>/internal/pkg`), and appending to `schema.sql`. Each table `add`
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
- `--cmd` and `--db` pick the entry and the database when there is more than
  one; with exactly one, it is chosen.
- `add capability` brings a capability to a service that grew into needing
  it. A capability is in the service when its package under `internal/pkg`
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

A capability layer holds two more templates, which only `add capability`
renders: `guide.md.tmpl`, the guide for a context, and, when the layer has
tables, `patch.sql.tmpl`, the `Intent`, `Compatibility` and `Reversal`
header of the patch that creates them. `add capability` renders the layer's
`files/` and each of its slots on its own, and puts the slot text where the
base's slot is: `new` and `add capability` write the same text.

`skeleton.Capabilities` is the registry: names in render order (`outbox`,
`idempotency`, `messaging`, `tasks`) and what each implies. `--with` takes
a comma-separated subset; an unknown name exits 2, and implied capabilities
are added. The registry also names each capability's package, by which
`add capability` finds it in a service. The packages keep the template's
names: `internal/pkg/outbox`, `idempotency`, `messagebus` and `task`; each table's `-- Owner:` is the
package that maps it. Each capability with a table tests that `schema.sql`
builds it as the contrib store's own schema does. Two layers cannot create
one path, so a file that several capabilities share lives in the base:
`internal/pkg/hostname.go`, the lease owner of `outbox` and `idempotency`,
is there, as in the template.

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
lint` runs `go tool jimu lint ./...`, so the jimu version `go.mod` pins checks
the service, then `$(GOLANGCI_LINT) run --allow-parallel-runners` (parallel
runs share golangci-lint's lock) with the skeleton's `.golangci.yml`, which carries the general Go checks jimu
leaves to golangci-lint: `forbidigo` (`uuid.New` and `uuid.NewString` give way
to `uuid.NewV7`), `depguard` (retired modules such as `github.com/pkg/errors`;
the `*test` support packages it names, which
`arch/test-code-isolation` holds for every such package and which the
skeleton drops once the template has, go-jimu/template#56) and `gosec`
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
  are deleted.
- A rule needing symbols the service never uses is inactive, so capability
  awareness needs no configuration. Components symbols are registered once in
  the known-symbol index.
- Packages load with the `integration` build tag too; unknown build tags warn.
- A rule group that artifacts activate is silent when jimu finds none, and
  a missing schema reads like a schema that passed. So a full run on a
  service that uses xorm and has no `migrations/<db>/schema.sql` warns on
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
- CI and CODEOWNERS (written by `new --owner`, covering this file, the
  Makefile, workflows and migrations) are the boundary; editor hooks only
  prevent accidents.

## Feedback

`feedback` closes the loop from a service back to jimu: a problem, an idea
or praise becomes an issue on go-jimu/jimu.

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
real MySQL through `information_schema` in the skeleton's integration tests.

## Quality gates

| Gate | Checks |
|---|---|
| Rule tests | `analysistest` cases for and against every rule, on a fixture module the rule is active on |
| Rule mutations | every rule reports its mutations of the baseline service, alone ([Rule mutations](#rule-mutations)) |
| Golden | `new` output for every capability combination, stored as txtar |
| End to end | `new` without capabilities and with every capability → `go build`, `go vet`, `go tool jimu lint` with no findings |
| add | `new` with every capability → `add context` (local proto) and `add context --contract` against a test IDL module → the same checks; `add context` exit codes on a service that does not build and on an unsupported contract; `new` without capabilities → `add capability` for each capability → the same checks; a golden file per capability pins what `add capability` writes and its guide |
| Follow | `make follow`: the skeleton with every capability against the template commit `TEMPLATE_REF` pins, on every pull request; daily against the template's `master` |
| Cross-repository | template CI runs `go tool jimu lint` and the service gates on the code the skeleton follows: `make verify` (golangci-lint included), `make integration` against a real MySQL (testcontainers), and `make vulncheck` |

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
the baseline service: `new` with every capability, then `add context order`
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

`TestSkeletonFollowsTemplate` renders the skeleton with every capability
as `github.com/go-jimu/template` and compares it with a template checkout:

| Generated file | Must hold |
|---|---|
| `go.mod` | the same `go` directive, and every module the skeleton requires, jimu aside, at the template's version |
| `cmd/server/main.go`, `configs/server/defaults.yml`, `migrations/mysql/schema.sql` | the template only adds lines (its contexts' imports, modules and tables); the placeholder topic is exempt, since the template lists its own |
| every other file | byte for byte the template's |

Every file under the template's `internal/pkg` must also come from the
skeleton. `make follow` fetches the commit `TEMPLATE_REF` names in the
Makefile, so a merge to the template never breaks a jimu pull request; the
change that carries a template fix into the skeleton bumps `TEMPLATE_REF`
to the commit it carries. `make follow TEMPLATE_DIR=../template` checks a
local checkout. The `Follow` workflow runs the same check daily against
the template's `master`: its failure is the notice that the template moved
and the skeleton has not followed. The check needs the network, so `make
verify` leaves it out.

## Out of scope

`add` for event handlers, message handlers, tasks or use cases, and any
edit inside a context that exists: they change code a person wrote, so
`add capability --context` prints a guide instead; `jimu update`; releases, patch application and deployment manifests; IDL
repository scaffolding; semantic rules (invariant ownership, ubiquitous
language, authorization placement); how code uses goroutines; general Go
checks golangci-lint offers (the skeleton's `.golangci.yml` carries them).

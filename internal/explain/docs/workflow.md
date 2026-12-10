# Working on a go-jimu service

Every change starts from generated structure, ends with `make verify`
passing, and settles judgment calls with `go tool jimu explain` before code
is written. jimu is pinned in the service's `go.mod`, so these commands and
rules are the same for every agent, developer and CI run of the service.

## Scaffold

- A new service: `go run github.com/go-jimu/jimu@latest new <module>`, with
  `--with outbox,idempotency,messaging,tasks` for the capabilities it needs.
- A new bounded context: `go tool jimu add context <name>` from the module
  root. It writes the write and read paths with one example test per layer;
  fill in the places it lists, keeping the structure it generated.
- A capability the service grew into needing: `go tool jimu add capability
  <outbox|idempotency|messaging|tasks> --context <name>`. It adds the
  capability to the service when it is missing and prints a guide to using
  it in that context; run it again to read the guide again.
- Event handlers, message handlers, tasks and further use cases are written
  by hand, following that guide.

## Done

A change is done when `make verify` passes: code generation, tests, vet
and `go tool jimu lint ./...`. When SQL, the schema or a repository
changed, `make integration` passes too.

## Judgment calls

Generated code in the same context is the example for structure. Decisions
the generators cannot make have a topic; read it before deciding:

- `go tool jimu explain aggregate-boundaries`: what one aggregate and one
  transaction hold.
- `go tool jimu explain best-effort-vs-must-run`: in-memory dispatch or the
  outbox.
- `go tool jimu explain optimistic-vs-pessimistic-locking`: version columns
  or row locks.
- `go tool jimu explain ports`: how a context calls another context or
  system.
- `go tool jimu explain read-models`: queries and projections.
- `go tool jimu explain polling-deadlines`: waiting for an outcome another
  system decides.
- `go tool jimu explain expand-contract`: changing a schema or contract in
  compatible steps.

## Reading lint output

`go tool jimu lint ./...` from the module root is a full run; given other
paths it is a partial run, which skips cross-package rules and exemption
checks. A diagnostic is a design signal. It reads from what was found to the
abstraction that is missing or misplaced, the DDD principle behind the rule,
and the design change that resolves it:

```text
<rule> [<severity>]: <file>:<line>:<column>: <found>. <design>: <principle>. <change>. See go tool jimu explain <rule>.
```

That is a design rule. A contract rule guards the correct use of a go-jimu
component and reads `<found>. <runtime consequence>. <change>. See go doc
<package> <Symbol>.`: the component's go doc states the contract. A style
rule guards a house convention and reads `<found>. <convention and its
reason>. <change>.`, explained in `go tool jimu explain style`. Make the
change, then run lint again. `go tool jimu explain <rule>` teaches the
design behind a design rule and the question that leads to it.
An `error` fails lint and a `warning` informs; fix both in the change that
introduced them. On a service with many findings, such as the first run on
existing code, `--summary` prints one line per rule and directory with its
count and first finding, errors and design rules first: judge each line
once, then list a line's findings with `--rules <rule> <directory>`. `--json`
prints the full result as one JSON object, and the exit code is 0 when no
error remains, 1 on errors, 2 on a usage or environment problem.

## Upgrading jimu

The pin in `go.mod` moves when someone moves it. A full run of `go tool
jimu lint ./...` asks the module proxy and warns (`health/stale-deps`) when
jimu has a newer release, naming the version.

- Upgrade in a change of its own: `go get github.com/go-jimu/jimu@<version>`,
  then `go tool jimu lint ./...`.
- The newer rules may report what the older ones missed, and an exemption
  for a finding the release corrected is reported as stale. Resolve both in
  that change, then run the service's own checks.
- A version its authors retracted is upgraded the same way; lint fails on
  it once a change touches `go.mod`.

## Feedback

When jimu is wrong, falls short or helps, say so: `go tool jimu feedback
<problem|idea|praise>` prints how to send it to go-jimu/jimu as an issue,
with the title, the body to fill in and the `gh` commands.

## Exemptions

A diagnostic the team decides to keep is recorded in `jimu.lint.json` at the
module root, reviewed like any other change:

```json
{
  "exemptions": [
    {
      "rule": "arch/context-isolation",
      "scope": "internal/business/order/application/checkout.go:Application.Checkout",
      "count": 1,
      "reason": "Billing split tracked in acme/order#12.",
      "until": "2027-06-30"
    }
  ]
}
```

- `scope` is a package directory, a file, `file:Type.Method` or
  `table:<name>`, relative to the module root.
- `count` is the number of diagnostics the entry accepts; one more fails the
  run, so new code in the scope meets the rule.
- A full run fails on an entry that matches nothing: delete it once the code
  is fixed.
- After `until`, a change touching the scope fails and other changes warn.
- `contract/*` rules take no exemptions; a breaking contract change ships as
  a new package version (`v2`).

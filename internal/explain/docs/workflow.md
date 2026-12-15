# Working on a go-jimu service

Every change starts from generated structure, ends with `make verify`
passing, and settles judgment calls with `go tool jimu explain` before code
is written.

## Scaffold

- A new service: `go run github.com/go-jimu/jimu@latest new <module>`, with
  `--with outbox,idempotency,messaging,tasks` for the capabilities it needs.
- A new bounded context: `go tool jimu add context <name>` from the module
  root. It writes the write and read paths with one example test per layer;
  fill in the places it lists, keeping the structure it generated.
- A capability the service grew into needing: `go tool jimu add capability
  <outbox|idempotency|messaging|tasks> --context <name>`. It adds the
  capability to the service when it is missing and prints a guide to using
  it in that context.
- Event handlers, message handlers, tasks and further use cases are written
  by hand, following that guide.

## Where code goes

Code outside a use case's own layers is placed by three questions, in this
order, before it is written:

1. Does the service process run it? Code of another program of the module,
   such as an agent a sandbox runs, gets its own entry under `cmd` and its
   own directory under `internal`, and shares a wire contract with the
   service (`go tool jimu explain arch/program-boundary`).
2. Does it carry a business name or make a business decision? It belongs
   to the context that owns it, under `internal/business/<ctx>`. A concept
   several contexts have is declared in each, and a process that spans
   contexts is a context of its own.
3. Otherwise it is shared and decides nothing for the business, and lives
   in `internal/pkg`:
   - what the process starts or composes (a server, a database, a logger,
     anything with a lifecycle): a module of `internal/pkg/runtime`;
   - a client of another system that has its own model, used by the
     adapters of several contexts: `internal/pkg/clients/<system>`
     (`go tool jimu explain arch/clients-library`); one a single context
     uses stays in that context's `infrastructure`;
   - any other component, such as a clock a test replaces, decimal
     arithmetic or helpers two transports share: a package of its own
     under `internal/pkg`, which the service creates when it first has
     such code (`go tool jimu explain arch/pkg-shared`).

Lint holds code to the place it was put in. Whether the place is right
(is this business, which context owns the relationship to another system)
is decided in the design, before the code.

## Done

A change is done when `make verify` passes. When SQL, the schema or a repository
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
checks. A diagnostic is a design signal:

```text
<rule> [<severity>]: <file>:<line>:<column>: <found>. <design>: <principle>. <change>. See go tool jimu explain <rule>.
```

That is a design rule. A contract rule guards the correct use of a go-jimu
component and ends in `See go doc <package> <Symbol>`, where the component
states its contract; a style rule guards a house convention, explained in
`go tool jimu explain style`.
An `error` fails lint and a `warning` informs; fix both in the change that
introduced them. On a service with many findings, such as the first run on
existing code, `--summary` prints one line per rule and directory with its
count and first finding, errors and design rules first: judge each line
once, then list a line's findings with `--rules <rule> <directory>`. `--json`
prints the full result as one JSON object, and the exit code is 0 when no
error remains, 1 on errors, 2 on a usage or environment problem.

## Upgrading jimu

A full run of `go tool jimu lint ./...` asks the module proxy and warns
(`health/stale-deps`) when jimu has a newer release, naming the version.

- Upgrade in a change of its own: `go get github.com/go-jimu/jimu@<version>`,
  then `go tool jimu lint ./...`.
- The newer rules may report what the older ones missed, and an exemption
  for a finding the release corrected is reported as stale. Resolve both in
  that change, then run the service's own checks.
- A version its authors retracted is upgraded the same way; lint fails on
  it once a change touches `go.mod`.

## Feedback

A finding you accept, fix. One you take for wrong is a `problem`; one whose
conforming form you are still looking for is a `question`. Send either, an
`idea` or `praise` with `go tool jimu feedback <kind>`.

A finding you take for wrong keeps its code: write the form the design asks
for, record an exemption whose `reason` names the issue you sent, and let
the rule report it. Once jimu corrects the rule, the full run fails on that
entry as matching nothing, which is your signal to delete it. Code reshaped
to quiet a rule, such as an interface restated in another layer, stays
reshaped after the rule is corrected, with nothing to lead you back.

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
- `count` is the exact number of diagnostics the entry accepts; one more
  fails the run so new code in the scope meets the rule, and fewer hits
  fail a full run so `count` lowers as diagnostics are fixed.
- Two entries for the same rule use distinct, non-overlapping scopes.
- A full run fails on an entry that matches nothing: delete it once the code
  is fixed.
- After `until`, a change touching the scope fails and other changes warn.
- `contract/*` rules take no exemptions; a breaking contract change ships as
  a new package version (`v2`).

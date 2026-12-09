# Working on a go-jimu service

Every change starts from generated structure, ends with `make verify`
passing, and settles judgment calls with `go tool jimu explain` before code
is written. jimu is pinned in the service's `go.mod`, so these commands and
rules are the same for every agent, developer and CI run of the service.

## Scaffold

- A new service: `go run github.com/go-jimu/jimu@latest new <module>`, with
  `--with outbox,idempotency,messaging,tasks` for the capabilities it needs.
- A new bounded context: `go tool jimu add <name>` from the module root. It
  writes the write and read paths with one example test per layer; fill in
  the places it lists, keeping the structure it generated.
- Event handlers, message handlers, tasks and further use cases are added by
  hand, copying the shape of the generated ones in the same context.

## Done

A change is done when `make verify` (code generation, tests and the checks
in the Makefile) and `go tool jimu lint ./...` pass. When SQL, the schema or
a repository changed, `make integration` passes too.

## Judgment calls

Run `go tool jimu explain` to list the rules and topics, and read the topic
before deciding:

- `aggregate-boundaries`: what one aggregate and one transaction hold.
- `best-effort-vs-must-run`: in-memory dispatch or the outbox.
- `optimistic-vs-pessimistic-locking`: version columns or row locks.
- `port-and-acl`: how a context calls another context or system.
- `read-models`: queries and projections.
- `polling-deadlines`: waiting for an outcome another system decides.
- `expand-contract`: changing a schema or contract in compatible steps.

## Reading lint output

`go tool jimu lint ./...` from the module root is a full run; given other
paths it is a partial run, which skips cross-package rules and exemption
checks. Each diagnostic reads:

```text
<rule> [<severity>]: <file>:<line>:<column>: <what was found>. <Target state>; <change to make>. See go tool jimu explain <rule>.
```

Make the change the diagnostic names, then run lint again. `go tool jimu
explain <rule>` shows a compliant example and how to move existing code.
`go tool jimu lint --fix ./...` applies the fixes a rule marks safe (such as
`uuid.Must(uuid.NewV7())` for `uuid.New()`), lints again and reports what
remains.
Experimental rules report warnings for one minor version and become errors
in the next, so fix warnings in the change that introduced them. `--json`
prints the same result as one JSON object, and the exit code is 0 when no
error remains, 1 on errors, 2 on a usage or environment problem.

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

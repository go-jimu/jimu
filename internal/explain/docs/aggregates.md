# Aggregates and the domain model

An aggregate is a domain struct holding `event.Events`: its factory
creates it, its methods check the invariants and record Domain Events, and
`infrastructure/convert.go` restores it. Other models (DO, DTO, contract,
read model) sit at boundaries and translate by value. The context `jimu
add` generated is the reference shape.

## Aggregate boundaries

An aggregate holds the state one invariant checks atomically. Write the
invariant as a sentence ("an order's total equals the sum of its lines"):
what it reads and writes in the same instant is one aggregate; what it
only refers to is held by ID. A rule spanning aggregates ("at most three
open orders per customer") moves into one aggregate that owns the count, or
is checked against a read model and repaired by a compensating step,
chosen by the cost of a rare violation. A second aggregate changes in a
must-run Event Handler reacting to the first one's event. Frequent
`ErrConcurrentModification` on one row, or a use case loading several
aggregates to decide, means the boundary needs redrawing.

## ddd/aggregate-mutate-via-methods

Code outside domain assigns an aggregate's field, so the decision behind
the change lives in the caller. Which business operation is this change?
Name it as a method on the aggregate that checks the invariant and records
the event, and call that method.

## ddd/no-stale-aggregate-reuse

The aggregate changes after `Save`, so the returned state drifts from the
stored row and its `version`. Is the later change part of the same
operation, or a reaction to it? Run the whole command before `Save`, or
raise an event that a handler applies in its own transaction.

## ddd/no-literal-aggregate-new

An aggregate built as a literal outside its factory, or restored without
`Validate()`, has drifted from the generated shape; follow the generated
factory and `convert.go` in the same context.

## ddd/pure-mapping

I/O in `convert.go` or `assembler.go` has drifted from the generated shape,
where the repository or use case does the I/O and the mapping only
translates; follow the generated files in the same context.

## ddd/convert-copy-mutable-fields

`convert.go` clones slices, maps and `[]byte`, so the aggregate and its DO
each own their state.

## ddd/uuid-v7-only

IDs come from `uuid.Must(uuid.NewV7())`: time-ordered keys keep
primary-key inserts sequential. `go tool jimu lint --fix` rewrites
`uuid.New()` and `uuid.NewString()`.

## ddd/no-infra-tags-in-domain

An `xorm`, `db`, `yaml` or `protobuf` tag on a domain type means a storage,
configuration or wire format has entered the model. Which boundary owns
that format? Give it its own model there (a DO in `infrastructure/do.go`, a
DTO, the contract) and translate in `convert.go` or the assembler. Domain
Events are the one domain type with `json` tags, because the outbox stores
them as JSON.

## ddd/no-validate-tags-outside-domain

A `validate` tag on a command, DTO or DO states an invariant where the
domain is blind to it. Which domain value does the rule belong to? Put
the tag on that domain field, checked once by the factory or `Validate()`,
and let commands carry plain fields.

## fsm/contract-rules

A state machine built inside a function or in infrastructure spreads the
aggregate's lifecycle across copies and layers. Which aggregate owns these
states? Define its machine in that aggregate's domain package as a
package-level `var <agg>Machine = fsm.MustFreeze(...)`, checked when the
package loads, with labels `<aggregate>.<state>` such as `order.paid`.

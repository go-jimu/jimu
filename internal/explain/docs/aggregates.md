# Aggregates and the domain model

An aggregate is a domain struct holding `event.Events`: its factory
creates it, its methods check the invariants and record Domain Events, and
infrastructure restores it from stored rows and calls `Validate()`. Any
domain type with a `NewXxx` factory or a `Validate()` method guards
invariants the same way. Other models (data object, DTO, contract, read
model) sit at boundaries and translate by value. The context `jimu add`
generated is the reference shape.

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

## ddd/change-through-methods

Code outside domain and infrastructure assigns a field of a domain type
that guards invariants, so the decision behind the change lives in the
caller. Which business operation is this change? Name it as a method on the
type that checks the invariant and records the event, and call that method.

## ddd/no-stale-aggregate-reuse

The aggregate changes after `Save`, so the returned state drifts from the
stored row and its `version`. Is the later change part of the same
operation, or a reaction to it? Run the whole command before `Save`, or
raise an event that a handler applies in its own transaction.

## ddd/create-through-factory

Application or transport building such a type as a literal, or converting
into it as in `domain.Email(s)`, skips the checks its factory makes. Which
inputs does creating it take? Pass them to the factory, grouped in a plain
parameter type when there are many. Infrastructure restores stored state
with a literal and returns it once `Validate()` passes.

## ddd/pure-mapping

A function mapping between a domain type and a DTO or data object that
holds a Repository or Transactor, or does I/O, mixes loading with
translation. Which caller needs the data? The repository, use case or
handler loads it and passes the result to the mapping. Application maps
entities to DTOs only; an entity comes from its repository or factory.

## ddd/convert-copy-mutable-fields

A mapping between a domain type and a data object that assigns a slice, map
or `[]byte` as it is leaves both models sharing one backing store. Which
model owns the state? Each does: copy with `slices.Clone`, `maps.Clone` or
`bytes.Clone`.

## ddd/no-infra-tags-in-domain

An `xorm`, `db`, `yaml` or `protobuf` tag on a domain type means a storage,
configuration or wire format has entered the model. Which boundary owns
that format? Give it its own model there (a data object in infrastructure,
a DTO, the contract) and translate between the models there. Domain
Events are the one domain type with `json` tags, because the outbox stores
them as JSON.

## ddd/no-validate-tags-outside-domain

In `internal/business`, a `validate` tag on a command, DTO or data object
states an invariant where the domain is blind to it. Which domain value
does the rule belong to? Put the tag on that domain field, checked once by
the factory or `Validate()`, and let commands carry plain fields; transport
input states wire checks in its contract.

## fsm/contract-rules

A state machine built inside a function or in infrastructure spreads the
aggregate's lifecycle across copies and layers. Which aggregate owns these
states? Define its machine in that aggregate's domain package as a
package-level `var <agg>Machine = fsm.MustFreeze(...)`, checked when the
package loads, with labels `<aggregate>.<state>` such as `order.paid`.

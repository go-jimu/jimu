# Aggregates and the domain model

An aggregate is a domain struct holding `event.Events`: its factory
creates it, its methods check the invariants and record Domain Events, and
infrastructure restores it from stored rows. Any domain type with a factory
(an exported function of its package returning it, whose parameters are
all of other types, such as `NewOrder` or `ParseEmail`) or a `Validate()`
method guards invariants the same way.
Other models (data object, DTO, contract, read model) sit at boundaries and
translate by value. The context `jimu add context`
generated is the reference shape.

## Aggregate boundaries

An aggregate holds the state one invariant checks atomically. Write the
invariant as a sentence ("an order's total equals the sum of its lines"):
what it reads and writes in the same instant is one aggregate; what it
only refers to is held by ID. A rule spanning aggregates ("at most three
open orders per customer") moves into one aggregate that owns the count, or
is checked against a read model and repaired by a compensating step,
chosen by the cost of a rare violation. A decision that reads several
aggregates and changes none is a Domain Service: a function of `domain`
that the use case hands the aggregates it loaded.
Frequent `ErrConcurrentModification` on one row means the boundary needs
redrawing, and a use case that decides between several aggregates itself
holds a decision of a Domain Service or of one aggregate.

One transaction saves one aggregate, without exception. When a command
seems to change several, ask in this order:

1. Does a delay cost only waiting? The second aggregate changes in a
   must-run Event Handler reacting to the first one's event.
2. Can the course between them stop or be refused half way? Then something
   remembers how far it has come: an aggregate of its own, or a reservation
   one of them holds.
3. Does one rule bind them at every moment, with no state in between to
   remember? The aggregate that owns the rule holds what the rule reads and
   writes. It need not be the sum of the ones at hand, and contention on it
   is the cost of the rule.

A transfer between two Wallets is the second case. The business asks after
the transfer once it has started, so `Transfer` is an aggregate with a
state per stage, and each step saves one aggregate and follows from the
event of the step before:

| Step | Saves | Accepted | Refused |
|---|---|---|---|
| request | Transfer | hold | - |
| hold the amount | payer's Wallet | receive | Transfer fails |
| receive the amount | payee's Wallet | take the held amount | release the hold |
| take the held amount | payer's Wallet | Transfer completes | never |
| release the hold | payer's Wallet | Transfer fails | never |

A refusal is an event as well as a success. Steps that can be refused come
first; the steps that finish or undo the course are accepted in every
state, a frozen or closed Wallet included, or the money has nowhere to go.
Event Handlers run at least once, so a Wallet applies each step of one
Transfer once. Other orders serve too, such as debiting first and refunding
on a refusal, when the refund is accepted in every state.

## ddd/change-through-methods

Code outside domain and infrastructure assigns a field of a domain type
that guards invariants, so the decision behind the change lives in the
caller. Which business operation is this change? Name it as a method on the
type that checks the invariant and records the event, and call that method.

## ddd/no-stale-aggregate-reuse

The aggregate changes after a Repository write such as `Save` took it, so
the returned state drifts from the stored row and its `version`. Is the
later change part of the same operation, or a reaction to it? Run the whole
command before the write, or raise an event that a handler applies in its
own transaction. A write inside a callback counts at the call that runs it,
such as `Within`. The method bodies sit in domain, so a change is read from
the call: a pointer-receiver method returning nothing or only an `error`,
except `Validate()`, which checks the invariants.

## ddd/create-through-factory

Application or transport building such a type as a literal (`T{}`
included), converting into it as in `domain.Email(s)`, or creating its
zero value with `new(T)`, skips the checks its factory makes. Which inputs
does creating it take? Pass them to the factory, grouped in a plain
parameter type when there are many; a variable the factory assigns later
is declared with `var x T`.
Infrastructure restores stored state with a literal and checks only its
structure, such as a non-empty ID and `version >= 1`: the invariants held
when the state was created and changed, and tightening one for stored data
is a data migration (`expand-contract`).

## ddd/pure-mapping

A function mapping between a domain type and a DTO or data object that
holds a Repository or Transactor, or does I/O, mixes loading with
translation. Which caller needs the data? The repository, use case or
handler loads it and passes the result to the mapping. Application maps
aggregates to DTOs; a mapping from an application type to an aggregate
calls the aggregate's factory, and a stored aggregate comes from its
repository. I/O is a call taking a `context.Context`, or a call into
`net`, `net/http`, `os` or `database/sql` that returns an error or works on
one of their handles (a connection, file, client or `ResponseWriter`); a
value helper such as `net.ParseIP` maps values.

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
Events and the struct types their fields reach are the domain types with
`json` tags, because the outbox stores them as JSON. A type with its own
`MarshalJSON` counts as well, together with the types its fields reach:
its method may encode its fields, as in `json.Marshal(plain(c))`, so its
tags are allowed; `outbox/event-json-tags` requires them only up to it,
because the method decides the shape.

## ddd/validate-tags-in-domain-or-transport

In `internal/business`, a `validate` tag on an application command or DTO,
or on an infrastructure data object, states an invariant where the domain
is blind to it. Is it a business rule or a check on the wire format? A
business rule goes on the domain field, checked once by the factory or
`Validate()`, and the command carries plain fields; a wire-format check
goes on the transport request type, or into the contract when one
describes the request.

## fsm/transitions-outside-infra

Transitions defined in infrastructure put the aggregate's lifecycle in an
adapter. Which aggregate owns these states? Define its states and
transitions in that aggregate's domain package, and let infrastructure
persist the current state.

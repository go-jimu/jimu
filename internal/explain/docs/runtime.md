# Runtime, errors and observability

`internal/jimu` is the runtime every context shares: it initialises and
composes infrastructure (database, Kafka, telemetry, the connect server)
and the capability components built on it (event bus, outbox, task,
idempotency), and leaves every business decision to the contexts. Each top-level package is
a runtime module with an exported `Module`, composed by an entry under
`cmd` directly or through `jimu.Module`, and `jimu.Lifecycle` starts and
stops what the modules contribute.

## arch/runtime-modules

A top-level package of `internal/jimu` without a `Module`, or whose `Module`
no entry composes, is shared code with no runtime role, or a runtime the
process never starts. What does the package run? Export a `Module` that
provides it and compose it from `jimu.Module` or the entry; layer-neutral
code moves to `internal/pkg`, a business concept to its context.

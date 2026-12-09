# Runtime, errors and observability

`internal/pkg` is the runtime every context shares: it initialises and
composes infrastructure (database, Kafka, telemetry, the connect server)
and the capability components built on it (event bus, outbox, task,
idempotency), and leaves every business decision to the contexts. Each top-level package is
a runtime module with an exported `Module`, composed by an entry under
`cmd` directly or through `pkg.Module`, and `pkg.Lifecycle` starts and
stops what the modules contribute.

## arch/pkg-runtime-modules

A top-level package of `internal/pkg` without a `Module`, or whose `Module`
no entry composes, is shared code with no runtime role, or a runtime the
process never starts. What does the package run? Export a `Module` that
provides it and compose it from `pkg.Module` or the entry; a plain helper
moves to the context or library that owns it.

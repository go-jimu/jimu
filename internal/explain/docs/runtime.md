# Runtime, errors and observability

`internal/pkg/runtime` is the runtime every context shares: it initialises and
composes infrastructure and the capability components built on it, provides
the one instance of each shared component and client, and leaves every
business decision to the contexts. Each top-level package is
a runtime module with an exported `Module`, composed by an entry under
`cmd` directly or through `runtime.Module`, and `runtime.Lifecycle` starts and
stops what the modules contribute.

## arch/runtime-modules

A top-level package of `internal/pkg/runtime` without a `Module`, or whose `Module`
no entry composes, is shared code with no runtime role, or a runtime the
process never starts. What does the package run? Export a `Module` that
provides it and compose it from `runtime.Module` or the entry. A package
that starts nothing is a library: a component moves to `internal/pkg`
beside the runtime and a client of another system to
`internal/pkg/clients/<system>`, each with a constructor that a runtime
module provides; a business concept moves to its context.

## obs/no-manual-span-in-business

Tracing SDK imports inside `application` or `transport` tie use cases and
handlers to a telemetry backend and duplicate the spans that interceptors,
repositories and runtime hooks already open. Does this span belong to an
infrastructure adapter or to runtime instrumentation? Leave `go.opentelemetry.io/otel/*`
to `infrastructure` and `internal/pkg/runtime`, and record business context
through structured logs (`log/slog`) and `observe.Observer`.

## wiring/no-bare-goroutine-in-business

A bare `go` statement inside `domain` or `application` runs outside
`lifecycle.Group`, so shutdown drops in-flight work, panics crash the process
and retries vanish. Is this work a reaction to a committed event, a deferred
job, an I/O stream adapter or a process-wide background loop? Move event
reactions to `event`/`outbox`, deferred work to `task`, protocol stream pumps
to `infrastructure` and supervised loops to a `lifecycle.Runner` or
`lifecycle.Service` under `internal/pkg/runtime`.

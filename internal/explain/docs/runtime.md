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

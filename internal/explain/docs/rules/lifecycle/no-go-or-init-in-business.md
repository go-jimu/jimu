# Background work and setup follow the service lifecycle

Code in `internal/business` sets up state in constructors that fx calls in
the order the modules declare, and runs background work as a runtime: a
component in `internal/pkg` contributed with `pkg.Contribute`, started,
drained and stopped by `pkg.Lifecycle`. Each runtime has a constant, unique
`Runtime.Name`, so logs, health checks and shutdown errors name one
component. Name uniqueness is checked on full runs.

## Example

```go
var Module = fx.Module(
	"internal.outbox",
	fx.Provide(NewOutbox),
	pkg.Contribute(func(relay *eventoutbox.Outbox, logger *slog.Logger) pkg.Runtime {
		return pkg.Background("outbox", pkg.StageRelay, relay, logger)
	}),
)
```

## Moving existing code

- Move setup from `init()` into a constructor and provide it from
  `<ctx>.go`.
- Replace a goroutine started by business code with a task (`application/task`),
  an outbox handler, or a runtime contributed from `internal/pkg`.
- Rename one of two runtimes that share a name.

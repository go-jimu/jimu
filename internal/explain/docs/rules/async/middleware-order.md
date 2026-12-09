# Logging and observing wrap recovery

In `task.Chain`, `message.Chain` and `WithMiddleware`, the first middleware
is the outermost. `Logging` and `Observing` come before `Recover`, so they
see the error a recovered panic becomes and record it with the span and the
log record of the failed run.

## Example

```go
handler = task.Chain(handler,
	task.Logging(logger),
	task.Observing(observer),
	task.Recover(),
)
```

## Moving existing code

- Move `Logging(...)` and `Observing(...)` ahead of `Recover()` in the
  argument list.

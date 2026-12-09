# Each error is logged exactly once

A function that returns an error leaves the logging to the code that
handles the error: usually the transport adapter or the runtime at the
top, which logs it once with its full context. A best-effort Event
Handler, which returns nothing, is the code that handles its errors, so it
logs each one with `logging.Error(err)` before giving up.

## Example

```go
// returns the error; the RPC interceptor logs it once.
if err := a.repository.Save(ctx, user); err != nil {
	return err
}

// a best-effort handler logs what it gives up on.
func (h *RegistrationCountHandler) Handle(ctx context.Context, created domain.UserCreated) {
	if err := h.counter.Increment(ctx); err != nil {
		h.logger.WarnContext(ctx, "registration count skipped", logging.Error(err))
	}
}
```

## Moving existing code

- Log and return: delete the log call and return the error, adding context
  with `oops.With` where it starts.
- A dropped error in a best-effort handler: log it at Warn or Error with
  `logging.Error(err)`.

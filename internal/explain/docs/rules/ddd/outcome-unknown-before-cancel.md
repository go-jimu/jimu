# An unknown commit outcome is matched first

Error mapping in `transport/connectrpc` matches
`transaction.ErrOutcomeUnknown` before `context.Canceled` and
`context.DeadlineExceeded`. A ctx that ends during the commit makes the
outcome unknown: the transaction may have committed. Matching it first
tells the client to retry with the same request ID, or to check before
retrying, instead of reporting a plain cancellation.

## Example

```go
func mapError(err error) error {
	switch {
	case errors.Is(err, transaction.ErrOutcomeUnknown):
		return connect.NewError(connect.CodeUnknown, "outcome unknown; retry with the same request_id").WithCause(err)
	case errors.Is(err, context.Canceled):
		return connect.NewError(connect.CodeCanceled, "request canceled").WithCause(err)
	case errors.Is(err, context.DeadlineExceeded):
		return connect.NewError(connect.CodeDeadlineExceeded, "request deadline exceeded").WithCause(err)
	default:
		return connect.NewError(connect.CodeInternal, "internal server error").WithCause(err)
	}
}
```

## Moving existing code

- Add a `transaction.ErrOutcomeUnknown` case at the top of the mapping
  switch, or move the existing one above the context cases.

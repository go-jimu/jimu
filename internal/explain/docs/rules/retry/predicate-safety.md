# Retries name the errors they retry

`retry.Do` and `retry.DoValue` get `retry.WithErrors` with the transient
errors, or a `retry.WithIf` predicate that matches them. A retry then
repeats only work that is safe to repeat. `transaction.ErrOutcomeUnknown`
goes back to the caller, since the first attempt may have committed, and
the caller decides with its idempotency key.

## Example

```go
err := retry.Do(ctx, func(ctx context.Context) error {
	return a.billing.Charge(ctx, order.ID, order.Amount)
}, retry.WithErrors(billing.ErrUnavailable), retry.WithMaxAttempts(3))
```

## Moving existing code

- `retry.Do` without a predicate: list the transient errors of the call
  with `retry.WithErrors`.
- A predicate that returns `true`: match the transient errors in it with
  `errors.Is`.
- `ErrOutcomeUnknown` among the retried errors: remove it and let the
  caller retry with the same request ID.

# Errors are wrapped once, at their origin

An error becomes an `oops` error once, where it starts: where the module
creates it, or where it first takes it over from an external library. From
there it passes up unchanged, so each error carries one stack trace and one
set of context. `fmt.Errorf("%w: %w", ErrPermanent, err)` classifies an
error across a boundary and is a different thing.

## Example

```go
// infrastructure: the external error is wrapped where it is taken over.
func (r *userRepository) Get(ctx context.Context, id string) (*domain.User, error) {
	var data userDO
	if _, err := r.db.Session(ctx).ID(id).Get(&data); err != nil {
		return nil, oops.With("user_id", id).Wrap(err)
	}
	return userFromDO(&data)
}

// application: the module's own error passes up as it is.
user, err := a.repository.Get(ctx, cmd.UserID)
if err != nil {
	return err
}
```

## Moving existing code

- `oops.Wrap` around an error from the module's own function: return the
  error as it is. Context the wrap added belongs in `oops.With` where the
  error starts.
- A private helper that returns a library error unchanged: wrapping its
  result at the call site is the first wrap, which the rule accepts;
  wrapping inside the helper works as well.

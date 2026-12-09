# Idempotency scopes are constant and unique

`idempotency.Request.Scope` names one protected operation with a constant,
conventionally `<ctx>.<operation>`, and each scope appears once in the
repository. The Guard keys records by scope and client key, so a unique
scope keeps two operations from replaying each other's results. Uniqueness
is checked on full runs, which report both requests.

## Example

```go
const createUserScope = "user.create"

request := idempotency.Request{Scope: createUserScope, Key: cmd.RequestID, Fingerprint: fingerprint}
```

## Moving existing code

- Replace a computed scope with a constant next to the use case.
- Give each operation its own scope; existing records under the old scope
  expire with their TTL.

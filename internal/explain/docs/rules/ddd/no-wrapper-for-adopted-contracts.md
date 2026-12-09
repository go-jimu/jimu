# Adopted contracts are used as they are

Code depends on `transaction.Transactor`, `message.Publisher` and
`task.Enqueuer` directly. They are already small, provider-neutral
interfaces owned by components; using them as they are keeps fakes,
documentation and lint rules (which find `Within`, `Publish` and `Enqueue`
by these symbols) working across services.

## Example

```go
type Application struct {
	transactor transaction.Transactor
	repository domain.Repository
	dispatcher event.Dispatcher
}
```

## Moving existing code

- Replace the local interface with the components interface in fields and
  constructors, and delete the local declaration.

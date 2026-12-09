# Outbox handler names are constant and unique

Each `outbox.Bind`, `outbox.NewHandler` and `publish.Bind` handler has a
constant name, written as a `const` or returned by a `Name()` method that
returns one, and each name appears once in the repository. The outbox keys
every pending delivery by handler name, so a unique, stable name keeps each
handler's deliveries its own across deploys. Uniqueness is checked on full
runs (`go tool jimu lint ./...`), which report both registrations.

## Example

```go
const UserRegisteredHandler = "user.publish-user-registered"

func Bind(relay *outbox.Outbox, publisher message.Publisher) error {
	return publish.Bind(relay, UserRegisteredHandler, publisher, UserRegistered)
}

func (*RegistrationCountHandler) Name() string { return "user.count-daily-registrations" }
```

## Moving existing code

- Replace a computed name with a constant `<ctx>.<handler>`.
- When two handlers share a name, rename the newer one. A renamed handler
  starts with fresh deliveries, so let the old name's pending records drain
  (or migrate them) before the rename ships.

# Ports carry business capabilities

Ports declared in domain and application (repositories, ACL ports,
delivery ports) name what the business needs: `Save`, `Charge`,
`DeliverWelcome`. Starting and stopping belongs to the runtime: an adapter
that owns a connection or a loop registers its lifecycle in `internal/pkg`
with `pkg.Contribute` or an fx hook, and the use case sees only the
capability.

## Example

```go
// application/delivery.go
type WelcomeDeliveryPort interface {
	DeliverWelcome(ctx context.Context, welcome Welcome) error
}

// internal/pkg: the provider client's lifecycle stays with the runtime.
pkg.Contribute(func(client *mail.Client) pkg.Runtime {
	return pkg.Runtime{Name: "mail", Stage: pkg.StageMaintain, Service: client}
})
```

## Moving existing code

- Remove `Start`, `Close` or `Shutdown` from the port (and any embedded
  `io.Closer`), and register the adapter's lifecycle in `internal/pkg`.
- A use case that closes the adapter itself: let Lifecycle stop it at
  shutdown instead.

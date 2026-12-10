# jimu

`jimu` creates go-jimu services and keeps them to the go-jimu conventions.
Its users are mostly coding agents: every input is a flag, nothing is
overwritten, and every rule explains itself.

> Status: `new` creates a service with any of the capabilities
> (`--with outbox,idempotency,messaging,tasks`), `add context` adds a
> bounded context and `add capability` a capability; `lint` and `explain`
> work.
> [docs/rules.md](docs/rules.md) shows which rules are implemented.

## Usage

```bash
# Create a service.
go run github.com/go-jimu/jimu@latest new github.com/acme/order --with outbox,messaging

# Inside a service, jimu is a Go tool pinned in go.mod.
go tool jimu add context payment
go tool jimu add capability tasks --context payment
go tool jimu lint ./...
go tool jimu explain arch/layer-direction
go tool jimu feedback problem

# Upgrade it as its own pull request.
go get -tool github.com/go-jimu/jimu@latest
```

## Documentation

- [Principles](docs/principles.md): what jimu asks of a service and why.
- [Architecture](docs/architecture.md): commands, skeleton, contracts, lint
  engine, exemptions, dependency health.
- [Rules](docs/rules.md): every lint rule, its mechanism and its status.

## Development

```bash
make tools    # installs golangci-lint
make verify   # test, vet, lint: the definition of done
make follow   # the skeleton against the go-jimu/template commit TEMPLATE_REF pins (network); TEMPLATE_DIR=../template checks a local checkout
make e2e      # jimu new per capability combination and jimu add, then the service's make verify and make integration (network, buf, Docker)
```

## License

Apache License 2.0; see [LICENSE](LICENSE).

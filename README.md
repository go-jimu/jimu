# jimu

`jimu` creates go-jimu services and keeps them to the go-jimu conventions.
Its users are mostly coding agents: every input is a flag, nothing is
overwritten, and every rule explains itself.

> Status: `new` creates a service on MySQL or PostgreSQL
> (`--database mysql|postgresql`) with any of the capabilities
> (`--with outbox,idempotency,messaging,tasks`), `add context` adds a
> bounded context and `add capability` a capability; `lint` and `explain`
> work.
> [docs/rules.md](docs/rules.md) shows which rules are implemented.

## Usage

```bash
# Create a service.
go run github.com/go-jimu/jimu@latest new github.com/acme/order --with outbox,messaging
go run github.com/go-jimu/jimu@latest new github.com/acme/billing --database postgresql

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
make follow   # the skeleton against the go-jimu/template commits TEMPLATE_REF (master, MySQL) and TEMPLATE_REF_POSTGRESQL pin (network); TEMPLATE_DIR="../template ..." checks local checkouts
make census BASE=v0.4.2 SERVICES="../template ..."   # what the working tree reports on real services that the released jimu did not, and the reverse (network)
make e2e      # jimu new and jimu add on both databases, then go build, go vet and jimu lint on each service, and the rule mutations (network, buf)
```

## License

Apache License 2.0; see [LICENSE](LICENSE).

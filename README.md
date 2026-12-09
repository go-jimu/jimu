# jimu

`jimu` creates go-jimu services and keeps them to the go-jimu conventions.
Its users are mostly coding agents: every input is a flag, nothing is
overwritten, and every rule explains itself.

> Status: `new` creates the base service and `add` adds a bounded context.
> Capabilities (`--with`), `lint` and `explain` come next; the last two
> report "not implemented yet". [docs/rules.md](docs/rules.md) shows which rules are implemented.

## Usage

```bash
# Create a service.
go run github.com/go-jimu/jimu@latest new github.com/acme/order --with outbox,messaging

# Inside a service, jimu is a Go tool pinned in go.mod.
go tool jimu add payment
go tool jimu lint ./...
go tool jimu explain tx/single-aggregate-per-within

# Upgrade it as its own pull request.
go get -tool github.com/go-jimu/jimu@latest
```

## Documentation

- [Architecture](docs/architecture.md): commands, skeleton, contracts, lint
  engine, exemptions, dependency health.
- [Rules](docs/rules.md): every lint rule, its mechanism and its status.
- Decisions and their reasons: go-jimu/jimu#1. Candidate rules: go-jimu/jimu#2.

## Development

```bash
make tools    # installs golangci-lint
make verify   # test, vet, lint: the definition of done
make e2e      # jimu new and jimu add, then the service's make verify and make integration (network, buf, Docker)
```

## License

Apache License 2.0; see [LICENSE](LICENSE).

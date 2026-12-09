# AGENTS.md

Verify every change with `make verify`. Read `docs/architecture.md` and
`docs/rules.md` before changing behaviour; decisions and their reasons are
in go-jimu/jimu#1.

## Constraints

- **Dependencies**: jimu enters every service's module graph through
  `go get -tool`. Allowed: the standard library, `golang.org/x/tools`,
  `golang.org/x/mod`, `google.golang.org/protobuf`, `go.yaml.in/yaml/v3`.
  Adding any other module needs a decision recorded in go-jimu/jimu#1.
- **Go version**: keep the `go` directive at 1.26.0, the lowest version
  services support; a newer one would raise every service that upgrades jimu.
- **Output contract**: results on stdout, diagnostics on stderr, exit codes
  0, 1 and 2 as documented in `internal/cli`; no prompts; never overwrite.
- **Rules come from DDD**: every rule and `explain` document enforces a
  Domain-Driven Design principle (layer responsibility, aggregate and
  transaction boundaries, context isolation, Ports and their adapters).
  Name that principle in the rule's explain doc, and scope the rule by what
  each layer is for: infrastructure adapts Domain-owned and Application
  Ports, so any infrastructure file may use other contexts' contracts and
  any client (HTTP, gRPC, connect); domain and application never do, and
  transport serves only its own context's contracts.
- **Rules**: implementing, changing or deprecating a rule updates its row in
  `docs/rules.md` and the `CHANGELOG.md` in the same change. A rule's
  severity is fixed: `error` fails lint, `warning` informs; there is no
  stage. A rule ships once its false positives are fixed, and adding or
  tightening one is at least a minor version. Rule IDs are never removed: a
  renamed rule keeps its old ID in `Rule.Aliases`.
- **Docs**: write for agents. Package docs live in `doc.go`; a function doc
  is one sentence; no comments inside function bodies.
- **Wording**: diagnostics and `explain` documents lead from what was found
  to the design problem it reveals and the design change that resolves it;
  see "Guiding wording" in `docs/architecture.md`.
- **Releases**: the branch prefix picks the version bump (`major/` or
  `breaking/` major, `release/` minor, anything else patch). The
  `CHANGELOG.md` heading is the version the merge will be tagged.

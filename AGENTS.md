# AGENTS.md

Verify every change with `make verify`.

The documents in `docs/` are the authority for what jimu does:
`principles.md` (what jimu asks of a service and why), `architecture.md`
(how jimu is built) and `rules.md` (the rule catalog). Change them first,
then implement what they say. When the code cannot follow them, correct
the docs before the code. A decision and its reason are written in the
document it shapes.

## Constraints

- **Dependencies**: jimu enters every service's module graph through
  `go get -tool`. Allowed: the standard library, `golang.org/x/tools`,
  `golang.org/x/mod`, `google.golang.org/protobuf`, `go.yaml.in/yaml/v3`.
  Adding any other module needs a decision recorded in `docs/architecture.md`
  (Dependencies).
- **Go version**: keep the `go` directive at 1.26.0, the lowest version
  services support; a newer one would raise every service that upgrades jimu.
- **Output contract**: results on stdout, diagnostics on stderr, exit codes
  0, 1 and 2 as documented in `internal/cli`; no prompts; never overwrite.
- **Docs**: write for agents. Package docs live in `doc.go`; a function doc
  is one sentence; no comments inside function bodies.
- **Releases**: the branch prefix picks the version bump (`major/` or
  `breaking/` major, `release/` minor, anything else patch). The
  `CHANGELOG.md` heading is the version the merge will be tagged.

## Principles

1. Check finished work against the completion criteria. Don't double-check work you already verified.
2. Review the finished work once. Don't review every tool call.
3. Don't write out your reasoning.
4. Work from the goal, the reasons behind it, and the completion criteria. Don't follow a fixed sequence of steps unless the order matters.
5. Use general tools like shell or SQL. Keep a narrow tool only if it enforces a boundary.
6. Delegate to a sub-agent only when it's worthwhile. Don't treat delegation as required.
7. Plan around the real token limit. Don't stop early while the work is unfinished.
8. Use elapsed time against the limit to pace the work.
9. Don't add extra checks for IMPORTANT, MUST, or "be extra careful".

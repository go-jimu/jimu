# go-jimu modules stay at versions their authors stand behind

The service requires go-jimu modules (components, contrib, jimu) at
versions their authors still stand behind. When a release turns out to be
broken, its authors publish a fix and retract the bad versions in the
module's `go.mod`; a full run of `go tool jimu lint ./...` asks the module
proxy (`go list -m -u -retracted`) about every go-jimu module the service
selects and reports what it finds next to the `require` line:

- A retraction whose rationale carries `[critical]` (data loss, a security
  hole) fails every full run: the fix ships before anything else does.
- Another retraction fails a change that touches `go.mod` and warns
  elsewhere, so an upgrade PR moves past it while unrelated work goes on.
- A `Deprecated` notice on the module warns and names the successor.

Each finding carries the authors' rationale and the `go get` command that
reaches the fixed version. A module replaced by a `replace` directive is
left to the replacement. `GOPROXY=off` skips the check; a proxy that does
not answer warns locally and fails when `CI=true`, so CI always runs the
check. The proxy gets a minute to answer. Partial runs (some packages)
never touch the network.

## Example

```go
// go.mod, after go get github.com/go-jimu/components@v0.12.11
require (
	github.com/go-jimu/components v0.12.11
	github.com/go-jimu/contrib/event/outbox/xorm v0.3.4
)

tool github.com/go-jimu/jimu
```

## Moving existing code

- Run the `go get <module>@<version>` the finding names, then
  `go mod tidy`, and run `make verify`: a retracted version is usually
  fixed by the next patch release with no code change.
- When the fix needs a code change, the module's CHANGELOG names it under
  the fixed version.
- For a deprecated module, move imports to the successor its notice names
  and run `go mod tidy` so the old module leaves `go.mod`.

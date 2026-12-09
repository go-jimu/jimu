# Published local contracts stay compatible

Local contracts under `proto/<ctx>/public`, `proto/<ctx>/integration` and
`proto/<ctx>/task` stay wire-compatible with the merge-base of `--base`
(default `origin/$GITHUB_BASE_REF`, else `origin/HEAD`) and `HEAD`: callers,
consumers and queued tasks built against the old version keep working. A
breaking change ships as a new package version (`v2`) beside the old one;
`ignore_unstable_packages` in `buf.yaml` lets alpha and beta packages change
freely.

The rule runs `buf breaking --against <git dir>#ref=<merge-base>` with the
rules in `buf.yaml`, adding `subdir=<path>` when the module sits below the git
root, and limited to the public, integration and task directories present
on either side. It needs `buf` at `BUF_VERSION` (from the Makefile) or newer
on PATH; a missing or older buf stops lint with exit code 2 and the install
command. Without a merge-base (a shallow clone, or no remote) it warns and
skips: CI checks out with `fetch-depth: 0`. Private contracts and contracts
in IDL repositories are outside it; an IDL repository runs its own check.

`jimu.lint.json` rejects entries for `contract/*`: an exemption would be
stale right after the merge and block every later pull request.

## Example

```proto
// proto/order/public/v1/order.proto keeps field 2 reserved after removing it.
message Order {
  reserved 2;
  reserved "note";
  string id = 1;
}
```

```go
// The new behaviour lives in v2 beside v1 until callers move.
orderv1connect.NewOrderServiceHandler(v1Handler)
orderv2connect.NewOrderServiceHandler(v2Handler)
```

## Moving existing code

- Restore the removed or changed element, or reserve its number and name
  when removal was the intent and callers are gone.
- For a change callers must adopt, copy the contract to `v<N+1>`, serve both
  until callers move, then retire the old package.
- Install buf with `make tools` (`go install
  github.com/bufbuild/buf/cmd/buf@$(BUF_VERSION)`).

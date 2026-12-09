# Local contracts follow the contract layout

A local contract lives at `proto/<ctx>/<audience>/v<N>/<file>.proto`, where
the audience is `private`, `public`, `integration` or `task`. Its proto
package is `<ctx>.<audience>.v<N>` and its `go_package` is
`<module>/gen/<ctx>/<audience>/v<N>;<ctx><audience>v<N>`. The package name
is how lint and `add` recognise who may use the contract, and `gen/` is what
`buf generate` writes, so it holds only files with a generated-code header.

Third-party packages (`google.*`, `grpc.*`, ...) are skipped. A
hand-edited file that kept its generated header is beyond a lexical check;
`make verify` regenerates `gen/` and a diff shows the edit.

## Example

```proto
syntax = "proto3";

package order.public.v1;

option go_package = "example.com/acme/order/gen/order/public/v1;orderpublicv1";
```

```go
import orderpublicv1 "example.com/acme/order/gen/order/public/v1"
```

## Moving existing code

- An `internal` audience is `private`: move the file to
  `proto/<ctx>/private/v<N>` and rename the package, then regenerate.
- A proto file outside `proto/`: move it under the layout and regenerate
  with `buf generate`.
- Hand-written code in `gen/`: move it into the context's transport or
  infrastructure package next to the code that uses the contract.

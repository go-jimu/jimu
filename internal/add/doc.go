// Package add implements jimu add: it plans a bounded context from the
// context layers of the skeleton, writes it into a service, then generates,
// requires and builds what the context needs.
//
// Plan reads the service (go.mod, the entries under cmd/, the databases under
// migrations/), refuses what it would have to overwrite or what git could not
// restore (uncommitted changes in the entry's main.go, schema.sql, go.mod or
// go.sum), checks buf against the Makefile's BUF_VERSION for a local
// contract and refuses a buf.gen.yaml with clean: true, which would delete
// other contracts' generated code, or loads an external contract with
// package contract, and renders every change without writing:
//
//   - the context layer, plus context-local (proto, handler with Create and
//     Get) or context-external (a handler method per contract method);
//   - the buf layer's buf.yaml and buf.gen.yaml when the service has none;
//   - the entry's main.go, with <name>.Module inserted before pkg.Lifecycle
//     byte for byte and the context imported with astutil;
//   - schema.sql with the context's table appended, and a new patch
//     patches/<NNNN>_create_<name>.sql beside it, numbered after the highest
//     patch there, that creates the table under Intent, Compatibility and
//     Reversal headers, so the merge-base schema plus the patches still
//     builds schema.sql.
//
// Write applies the plan, runs buf generate --path proto/<name> for a local
// contract, go get for the modules the context imports and the service does
// not require directly, and go build for the entry and the context only. On
// any failure it removes what it created, the patch and generated code
// included, and restores main.go, schema.sql, go.mod and go.sum byte for
// byte.
//
// What the caller must change before add can run is a usage.ErrUsage error.
package add

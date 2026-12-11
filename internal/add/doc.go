// Package add implements jimu add, which adds a bounded context or a
// capability to a service that exists. Both are planned whole before
// anything is written, and a run that fails restores the service.
//
// # add context
//
// Plan plans a bounded context from the context layers of the skeleton, and
// Write writes it into the service, then generates, requires and builds
// what the context needs.
//
// Both commands render the skeleton on the service's database, which
// project.DatabaseOf reads from the contrib transaction adapter go.mod
// requires and the directories under migrations/; a service without one
// database is a usage error that names what add read. The tables go to
// migrations/<database>/schema.sql; other directories under migrations/ are
// left alone.
//
// Plan reads the service (go.mod, the entries under cmd/, its database),
// refuses what it would have to overwrite or what git could not
// restore (uncommitted changes in the entry's main.go, schema.sql, go.mod or
// go.sum), checks buf against the Makefile's BUF_VERSION for a local
// contract and refuses a buf.gen.yaml with clean: true, which would delete
// other contracts' generated code, or loads an external contract with
// package contract, and renders every change without writing:
//
//   - the context layer, plus context-local (proto, handler with Create and
//     Get) or context-external (a handler method per contract method);
//   - the buf layer's buf.yaml and buf.gen.yaml when the service has none;
//   - the entry's main.go, with <name>.Module inserted before runtime.Lifecycle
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
// # add capability
//
// PlanCapability resolves the capability with those it implies and plans
// each one the service lacks, which is each whose package under
// internal/pkg/runtime does not exist, as new --with renders it:
//
//   - the files of the capability's layer, its package and tests;
//   - the entry's main.go, with the layer's imports, its fields at the end
//     of type Option and its modules before runtime.Lifecycle;
//   - configs/<entry>/defaults.yml with the layer's sections appended;
//   - schema.sql with the layer's tables appended, and a new patch
//     patches/<NNNN>_add_<capability>.sql per capability that creates them
//     under the layer's Intent, Compatibility and Reversal header.
//
// It refuses uncommitted changes in those files, a name the entry already
// uses, a config section or a table that already exists, and an entry
// without type Option or defaults.yml. A capability whose package exists is
// left as it is. WriteCapability applies the plan, runs go get for the
// layer's modules and go build for the entry and internal/pkg/runtime, and
// restores the service on any failure; with nothing to add it does nothing.
//
// With a Context, PlanCapability also renders the capability's guide for
// that context, which must exist: the files to create there, the options to
// add to its Module, and the rules and explain topics that apply. The guide
// is the whole of what add does inside a context that exists, since how a
// context uses a capability depends on events, use cases and payloads a
// person wrote.
//
// What the caller must change before add can run is a usage.ErrUsage error.
package add

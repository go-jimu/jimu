// Package project reads the facts about a service that lint rules share: the
// module, the role of every package, the capabilities the service uses, the
// known components and contrib symbols, and the contracts it imports.
//
// A service has one transactional Database, MySQL or PostgreSQL, which no
// setting names: DatabaseOf and Model.Database take it from the contrib
// transaction adapter the service requires or imports, else from the name of
// its migrations directory, and the MySQL and PostgreSQL capabilities come
// from it. new, add and the rules all read this one fact. A schema's
// directory also decides how its SQL quotes (Schema.Dialect).
//
// List runs go/packages once with the integration build tag and test files,
// listing names, files, imports and modules of the packages and their
// dependencies without reading source, and builds a read-only Model from
// that alone; Listing.Parse then loads syntax (and types) for the units the
// caller needs. Load is List followed by Parse of every unit. Roles come from import paths alone
// (Classify): internal/business/<ctx>/<layer>/..., internal/pkg/runtime/...,
// cmd/..., gen/... (Model.Role also classifies the generated-code root
// buf.gen.yaml names, such as gen/go, as gen). Dependency categories and capabilities come from the
// known-package index in known.go; LookupSymbol and Model.Uses resolve known
// symbols, so a rename in components changes one table row.
//
// A contract is recognised by its generated-code header (protoc-gen-go,
// protoc-gen-connect-go) and then by the proto package decoded from the
// embedded descriptor or the connect service name, wherever it lives: local
// gen/ or an IDL module. Third-party descriptors (google.*, grpc.*,
// opentelemetry.*) are not contracts.
//
// Artifacts holds the facts read from non-Go files at the module root:
// migrations/<db>/schema.sql and patches/*.sql (lexical, see ParseSchema and
// ParsePatch: clauses they do not model are skipped, so generated columns,
// partitions, prefix or descending indexes and escaped quotes read cleanly),
// configs/<entry>/defaults.yml (go.yaml.in/yaml/v3), local .proto files
// (ParseProto), buf.gen.yaml's generated-code root (GenRoot, default gen)
// and the headers of the Go files below it, go.mod, buf.yaml, the Makefile's
// BUF_VERSION and README.md headings. The schema and local contracts
// capabilities come from them. Rules read these facts and never re-read the
// files.
package project

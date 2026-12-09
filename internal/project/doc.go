// Package project reads the facts about a service that lint rules share: the
// module, the role of every package, the capabilities the service uses, the
// known components and contrib symbols, and the contracts it imports.
//
// Load runs go/packages once with the integration build tag and test files,
// then builds a read-only Model. Roles come from import paths alone
// (Classify): internal/business/<ctx>/<layer>/..., internal/pkg/...,
// cmd/..., gen/.... Dependency categories and capabilities come from the
// known-package index in known.go; LookupSymbol and Model.Uses resolve known
// symbols, so a rename in components changes one table row.
//
// A contract is recognised by its generated-code header (protoc-gen-go,
// protoc-gen-connect-go) and then by the proto package decoded from the
// embedded descriptor or the connect service name, wherever it lives: local
// gen/ or an IDL module. Third-party descriptors (google.*, grpc.*,
// opentelemetry.*) are not contracts.
package project

// Package contract reads an external contract that add --contract binds: a
// package protoc-gen-connect-go generated, or the message package whose
// <name>connect subpackage it generated, in a module the service requires.
//
// Load type-checks the package from the service's directory with go list,
// so the methods it returns follow the real <Service>Handler interface:
// unary and streaming signatures, with messages from other packages under
// import aliases that do not collide. Each Method carries its parameter
// list and the statement that returns CodeUnimplemented, ready for a
// handler template.
//
// What the caller must change before Load can succeed (a module not yet
// required, several services and no service named, a contract generated for
// another connect major version) is a usage.ErrUsage error.
package contract

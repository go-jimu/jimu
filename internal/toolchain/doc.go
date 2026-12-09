// Package toolchain runs the external commands jimu needs: go and git, and
// later buf. Each command runs in the directory it acts on with the caller's
// context and environment, and its failure carries the command's output.
//
// Go.Modules and Go.Env answer what go list -m and go env report, the
// former optionally asking the module proxy about retractions.
//
// The go command runs with GOWORK=off: a service jimu writes is its own
// module, even inside a directory that a go.work covers. git answers which
// files a change touches, compared with the merge-base of a base revision.
package toolchain

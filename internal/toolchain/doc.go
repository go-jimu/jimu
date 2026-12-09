// Package toolchain runs the external commands jimu needs: go, git and
// buf. Each command runs in the directory it acts on with the caller's
// environment, and its failure carries the command's combined output.
//
// The go command runs with GOWORK=off: a service jimu writes is its own
// module, even inside a directory that a go.work covers.
package toolchain

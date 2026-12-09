// Package create implements jimu new: it plans a service from the skeleton,
// writes it into a new directory, then runs go mod tidy and go build there.
//
// Plan writes nothing, so --dry-run prints exactly the files Write creates.
// Write removes the directory when tidy or build fails, leaving the file
// system as it was.
//
// The service's go.mod requires the running jimu as a tool, at the version
// the binary was built as; Jimu.Replace points it at a local checkout
// instead, which jimu's end-to-end test uses.
package create

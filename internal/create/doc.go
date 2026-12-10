// Package create implements jimu new: it plans a service from the skeleton,
// writes it into a new directory, then runs go mod tidy and go build there.
//
// Request.Capabilities names the capability layers to add to the base; Plan
// resolves them with skeleton.Resolve (an unknown name is a usage.ErrUsage
// error) and reports the resolved list in Service.Capabilities.
//
// Request.Database names the database the service runs on, mysql or
// postgresql, and picks each layer's part for it; empty is mysql, and any
// other name is a usage.ErrUsage error. Service.Database reports it.
//
// Request.Owner, a GitHub team (@org/team) or user (@user), adds the
// skeleton.CodeOwners layer; any other non-empty value is a usage error.
//
// Plan writes nothing, so --dry-run prints exactly the files Write creates.
// Write removes the directory when tidy or build fails, leaving the file
// system as it was.
//
// The service's go.mod requires the running jimu as a tool, at the version
// the binary was built as; Jimu.Replace points it at a local checkout
// instead, which jimu's end-to-end test uses.
package create

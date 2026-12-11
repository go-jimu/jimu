// Command census compares what two versions of jimu report on real
// services: the released version given by -base and the working tree.
//
// make census runs it from the repository root with the service checkouts
// as arguments. It installs the base version from the module proxy, builds
// the working tree, runs `lint --json ./...` with each in every service, and
// prints a Markdown report on stdout: per service the findings by rule
// before and after, the findings that appeared and those that went, and
// the entries of the service's jimu.lint.json with their reasons. A finding
// is matched across versions by rule, file and line, so a reworded message
// is the same finding. The report names the services' files; it is read on
// the machine and stays there.
package main

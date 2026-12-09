// Package lint is the jimu lint engine.
//
// Run works in four phases: it loads the project model (internal/project)
// with the load mode the selected rules' costs need; runs every active
// package-scope analyzer on each package in parallel with a small driver that
// shares analyzer results within a package; on a full run (./... from the
// module root) runs the global rules over the per-package facts; then applies
// the exemptions in jimu.lint.json.
//
// An exemption absorbs up to count diagnostics of its rule in its scope (a
// package directory, a file, file:Symbol or table:<name>). A full run reports
// stale entries, entries over count, and expired ones (an error when the
// change touches the scope, a warning otherwise); a partial run applies the
// entries without checking them. contract/* rules take no exemptions.
//
// WriteText and WriteJSON print the result; Result.Failed decides exit code 1.
package lint

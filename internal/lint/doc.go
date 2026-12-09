// Package lint is the jimu lint engine.
//
// Run works in four phases: it lists the packages and builds the project
// model (internal/project) without reading source; runs every active
// package-scope analyzer on each package in parallel with a small driver that
// shares analyzer results within a package; on a full run (./... from the
// module root) runs the global rules over the per-package facts and their
// commands (contract/breaking, health/retracted-deps); then applies the
// exemptions in jimu.lint.json.
//
// Only packages the cache in Config.CacheDir misses are parsed, and
// type-checked only when an active rule's cost needs types. A cache entry
// holds a package's diagnostics and its global-rule facts, keyed by
// Config.Version, the active rules, the model fingerprint and a hash of the
// package's files and its dependencies (hash.go), so editing a package
// misses it and its dependents. Facts are cached as JSON decoded into the
// facts analyzer's ResultType; an active facts analyzer without ResultType
// turns the cache off for the run, and so does Config.Fix, since entries
// hold no fixes. Packages with load errors are never
// cached.
//
// An exemption absorbs up to count diagnostics of its rule in its scope (a
// package directory, a file, file:Symbol or table:<name>). A full run reports
// stale entries, entries over count, and expired ones (an error when the
// change touches the scope, a warning otherwise); a partial run applies the
// entries without checking them. contract/* rules take no exemptions.
//
// WriteText and WriteJSON print the result; Result.Failed decides exit code 1.
package lint

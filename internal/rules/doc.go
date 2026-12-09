// Package rules is the registry of jimu lint rules and the mechanisms that
// carry them.
//
// The registry (registry.go) is the source of truth: a test keeps
// docs/rules.md in step with every registered rule's metadata, every rule has
// an analysistest fixture module under testdata/<group>/<name> with cases for
// (// allowed) and against (// want) it, and every rule has an explain
// document in internal/explain.
//
// A package-scope rule is an analysis.Analyzer built from the project model.
// The import policy mechanism (importpolicy.go) turns a table of rows (source
// role, target role, category or contract) into such an analyzer; a global
// rule reads per-package facts in the global phase of a full run. A facts
// analyzer sets ResultType and returns a value that round-trips through
// encoding/json (exported fields, token.Position), so the lint cache can
// serve it.
//
// Artifact rules (schema/*, config/*, proto/*, hygiene/*) are global rules
// that join the artifact facts of project.Model with facts small analyzers
// record from Go code (persistence_facts.go, entry_facts.go, the README
// pointer analyzer); a rule over artifacts alone has no Facts analyzer.
// Their fixtures are modules under testdata/<group>/<name> with "want" and
// "allowed" markers in any file's comment syntax (--, # or //), run through
// lint.Run. contract/breaking is a Command: it runs buf breaking against the
// merge-base, and a missing or old buf is an environment error.
// health/retracted-deps is a Command too: it asks the module proxy about the
// go-jimu modules go.mod selects (tested in internal/lint against a local
// proxy).
//
// Every diagnostic is built with Message: what was found, the target state,
// then the change that reaches it. Tests reject guidance that names what to
// avoid instead of the target.
package rules

// Package rules is the registry of jimu lint rules and the mechanisms that
// carry them.
//
// The registry (registry.go) is the source of truth: a test keeps
// docs/rules.md in step with every registered rule's metadata, every rule has
// an analysistest fixture module under testdata/<group>/<name> with cases for
// (// allowed) and against (// want) it (module checks are tested in
// internal/lint against a local module proxy), and every rule has an explain
// document in internal/explain.
//
// A package-scope rule is an analysis.Analyzer built from the project model.
// The import policy mechanism (importpolicy.go) turns a table of rows (source
// role, target role, category or contract) into such an analyzer; a global
// rule reads per-package facts in the global phase of a full run. A Module
// check (health.go) reads the module as a whole on full runs, such as its
// requirements against the module proxy, and may set each Finding's severity;
// experimental rules still only warn (Rule.Report).
//
// Every diagnostic is built with Message: what was found, the target state,
// then the change that reaches it. Tests reject guidance that names what to
// avoid instead of the target.
package rules

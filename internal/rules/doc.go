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
// rule reads per-package facts in the global phase of a full run.
//
// Artifact rules (schema/*, config/*, proto/*, hygiene/*) are global rules
// that join the artifact facts of project.Model with facts small analyzers
// record from Go code (persistence_facts.go, entry_facts.go, the README
// pointer analyzer); a rule over artifacts alone has no Facts analyzer.
// Their fixtures are modules under testdata/<group>/<name> with "want" and
// "allowed" markers in any file's comment syntax (--, # or //), run through
// lint.Run. contract/breaking is a Command: it runs buf breaking against the
// merge-base, and a missing or old buf is an environment error.
//
// The transaction-region mechanism (txregion.go) is one shared analyzer,
// required by every tx-mechanism rule, so the driver builds SSA and regions
// once per package. A region is a Within/DoWithin/inbox callback plus every
// package function, method and closure it reaches statically, with the
// origin of each call's ctx (the callback's, detached, background, other).
// regionRule (tx.go) turns a check over regions into a rule. Custom rules use
// customRule or ssaRule (custom.go); symbols resolve through
// project.LookupSymbol via isSymbol (symbols.go).
//
// Every diagnostic is built with Message: what was found, the target state,
// then the change that reaches it. Tests reject guidance that names what to
// avoid instead of the target.
package rules

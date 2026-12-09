// Package explain prints the explanations embedded in jimu: the rule list, a
// rule group, one rule with its metadata and document, or a topic.
//
// Rule documents live in docs/rules/<group>/<name>.md and open with the
// target and its reason, then "## Example" with code to copy, then "## Moving
// existing code". Topics live in docs/topics/<name>.md: workflow, which is
// where agents learn how to work on a service, and the judgment topics. Tests
// require a document for every registered rule and check that each document
// opens with its target.
package explain

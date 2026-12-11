// Package explain prints the documents embedded in jimu: an index of the
// documents, judgment topics and rule groups; one group's rules; one rule
// with its metadata and its section or go doc target; a whole document; or one topic.
//
// The documents live in docs/<name>.md: workflow, which is where agents learn
// how to work on a service, one document per DDD principle, and style for
// the house conventions. A document opens with its target, then has "## "
// sections: a judgment topic, named by the slug of its title, or a rule,
// named by its ID. A design rule's section goes from the misfit signal
// through the design question to the go-jimu shape, as code where a
// sentence leaves the form open; a style rule's section states the
// convention and its reason. A contract rule has
// no section: explain prints its metadata and the go doc target that states
// the contract (rules.Rule.GoDoc). The index lists groups rather than rules,
// so an agent reads the group that matters and then one rule. Tests require
// one section per design and style rule and none for contract rules, and
// target openings; what a section holds is judged in review ("explain" in
// docs/architecture.md).
package explain

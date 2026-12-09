// Package explain prints the documents embedded in jimu: an index of the
// documents, judgment topics and rule groups; one group's rules; one rule
// with its metadata and section; a whole document; or one topic.
//
// The documents live in docs/<name>.md: workflow, which is where agents learn
// how to work on a service, and one document per DDD principle. A principle
// document opens with its target design, then has "## " sections: a judgment
// topic, named by the slug of its title, or a rule, named by its ID. A rule
// section is a few sentences from the misfit signal through the design
// question to the go-jimu shape; an engineering rule's section (see
// rules.Rule.Engineering) states its target and reason. The index lists
// groups rather than rules, so an agent reads the group that matters and then
// one rule. Tests require one section per registered rule, short rule
// sections, target openings and a word budget for the whole corpus.
package explain

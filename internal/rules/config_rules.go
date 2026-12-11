package rules

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-jimu/jimu/internal/project"
)

var capabilityAndTopicsSync = Rule{
	ID:        "config/capability-and-topics-sync",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: project.ComponentsModule + "/config/loader", Symbol: "Load"},
	Checks:    "`Option` fields, enabled modules and `defaults.yml` sections agree and implement `Validate() error`, declared, promoted or reached through a type alias, whose finding names the type the alias stands for; `message.Bind` kinds match `kafka.topics` in each `defaults.yml` that lists topics; a service whose message bus derives its topics from the bound handlers leaves `kafka.topics` out",
	Severity:  SeverityError,
	Mechanism: MechArtifact,
	Cost:      CostTypes,
	Scope:     ScopeGlobal,
	Global:    joinGlobal(entryAnalyzer, checkCapabilityAndTopicsSync),
}

var timeoutBudgets = Rule{
	ID:        "config/timeout-budgets",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: "github.com/go-jimu/contrib/message/kafka", Symbol: "NewConsumer"},
	Checks:    "`max-poll-records × handler-timeout < rebalance-timeout` (60s when the key is absent), `idempotency.retention >= lease`, `outbox.max-backoff >= min-backoff`; deployment manifests are out of scope",
	Severity:  SeverityError,
	Mechanism: MechArtifact,
	Cost:      CostArtifacts,
	When:      []project.Capability{project.CapOutbox, project.CapIdempotency, project.CapMessaging},
	Scope:     ScopeGlobal,
	Global:    artifactGlobal(checkTimeoutBudgets),
}

const messagePackage = "github.com/go-jimu/components/message"

var sectionGuide = "The loader fills Option from defaults.yml section by section, so a section without its field is dropped, a field without its section starts empty, and an unvalidated section fails only once it is used"

func checkCapabilityAndTopicsSync(m *project.Model, facts []any) []Finding {
	byEntry := map[string]project.Defaults{}
	var out []Finding
	for _, d := range m.Artifacts.Defaults {
		byEntry[d.Entry] = d
		if d.Err != nil {
			out = append(out, parseErrorFinding(m, d.Path, d.Err, Guidance{Design: "The service stops at startup while it loads defaults.yml", Change: "Fix the YAML at the reported line"}))
		}
	}
	validators := map[string]bool{}
	aliases := map[string]aliasTarget{}
	all := entries(facts)
	for _, e := range all {
		for typ := range e.Validators {
			validators[e.Pkg+"."+typ] = true
		}
		for name, target := range e.Aliases {
			aliases[e.Pkg+"."+name] = target
		}
	}
	for _, e := range all {
		role := m.Role(e.Pkg)
		if role.Area != project.AreaCmd || len(e.Options) == 0 {
			continue
		}
		entry, _, _ := strings.Cut(role.Sub, "/")
		d, ok := byEntry[entry]
		if !ok {
			out = append(out, Finding{Position: e.Options[0].Type.Pos, Message: Message(
				fmt.Sprintf("cmd/%s has an Option struct and no configs/%s/defaults.yml", entry, entry),
				Guidance{Design: sectionGuide, Change: fmt.Sprintf("Create configs/%s/defaults.yml with one section per Option field", entry)})})
			continue
		}
		if d.Err == nil {
			out = append(out, entryFindings(m, e, entry, d, validators, aliases)...)
		}
	}
	return append(out, topicFindings(m, all)...)
}

func entryFindings(m *project.Model, e *entryFacts, entry string, d project.Defaults, validators map[string]bool, aliases map[string]aliasTarget) []Finding {
	var out []Finding
	sections := map[string]bool{}
	for _, s := range d.Sections() {
		sections[s.Value] = true
	}
	fields := map[string]bool{}
	typed := map[string]bool{}
	for _, o := range e.Options {
		fields[o.Section] = true
		path := o.Type.resolve(m)
		typed[path] = true
		if !sections[o.Section] {
			out = append(out, Finding{Position: o.Type.Pos, Message: Message(
				fmt.Sprintf("Option field %s reads section %s, which %s lacks", o.Name, o.Section, d.Path),
				Guidance{Design: sectionGuide, Change: fmt.Sprintf("Add a %s: section with the shipped defaults to %s", o.Section, d.Path)})})
		}
		if m.Role(path).Area != project.AreaExternal && !validators[path+"."+o.Type.Name] {
			found := fmt.Sprintf("Option field %s has type %s.%s, which has no value-receiver Validate() error", o.Name, o.Type.Qualifier, o.Type.Name)
			change := fmt.Sprintf("Add func (c %s) Validate() error to %s that checks the section at start", o.Type.Name, path)
			if target, ok := aliases[path+"."+o.Type.Name]; ok {
				found = fmt.Sprintf("Option field %s has type %s.%s, an alias of %s in %s, which has no value-receiver Validate() error", o.Name, o.Type.Qualifier, o.Type.Name, target.Name, target.Pkg)
				change = fmt.Sprintf("Add func (c %s) Validate() error to %s that checks the section at start", target.Name, target.Pkg)
				if m.Role(target.Pkg).Area == project.AreaExternal {
					change = fmt.Sprintf("Declare %s in %s as a type of its own that holds %s and has a value-receiver Validate() error checking the section at start", o.Type.Name, path, target.Name)
				}
			}
			out = append(out, Finding{Position: o.Type.Pos, Message: Message(found, Guidance{Design: sectionGuide, Change: change})})
		}
	}
	for _, s := range d.Sections() {
		if !fields[s.Value] {
			out = append(out, fileFinding(m, d.Path, s.Line, fmt.Sprintf("section %s in %s has no Option field in cmd/%s", s.Value, d.Path, entry),
				Guidance{Design: sectionGuide, Change: fmt.Sprintf("Add a field tagged yaml:\"%s\" to Option in cmd/%s, or remove the section", s.Value, entry)}))
		}
	}
	for _, mod := range e.Modules {
		path := mod.resolve(m)
		role := m.Role(path)
		if role.Area != project.AreaRuntime || role.Sub == "" || typed[path] {
			continue
		}
		out = append(out, Finding{Position: mod.Pos, Message: Message(
			fmt.Sprintf("%s.Module runs in cmd/%s and Option has no field of a type from %s", mod.Qualifier, entry, path),
			Guidance{Design: sectionGuide, Change: fmt.Sprintf("Add the %s configuration type to Option with its yaml section in %s", mod.Qualifier, d.Path)})})
	}
	return out
}

func topicFindings(m *project.Model, all []*entryFacts) []Finding {
	if !m.Recognises(messagePackage) {
		return nil
	}
	var out []Finding
	for _, d := range m.Artifacts.Defaults {
		if !d.Has("kafka", "topics") {
			continue
		}
		topics := map[string]bool{}
		for _, t := range d.Values("kafka", "topics") {
			topics[t.Default()] = true
		}
		for _, e := range all {
			for _, c := range e.Consumers {
				kind, ok := consumedKind(m, c)
				if !ok || topics[kind] {
					continue
				}
				out = append(out, Finding{Position: c.Pos, Message: Message(
					fmt.Sprintf("message.Bind binds %s to %s, which kafka.topics in %s lacks", c.Handler, kind, d.Path),
					Guidance{
						Design: "The consumer subscribes to kafka.topics alone, so a bound kind outside the list leaves its handler idle and its messages unconsumed",
						Change: fmt.Sprintf("Add - %s to kafka.topics in %s", kind, d.Path),
					})})
			}
		}
	}
	return out
}

// consumedKind returns the kind a message.Bind subscribes: its WithKind constant, or the protobuf name of its payload contract.
func consumedKind(m *project.Model, c consumer) (string, bool) {
	if c.Kind != "" {
		return c.Kind, true
	}
	contract, ok := m.Contract(c.PayloadPath)
	if !ok {
		return "", false
	}
	return contract.ProtoPackage + "." + c.PayloadName, true
}

// defaultRebalanceTimeout is what a service without kafka.rebalance-timeout holds a rebalance for: the constant of the skeletons before that key.
const defaultRebalanceTimeout = 60 * time.Second

func checkTimeoutBudgets(m *project.Model) []Finding {
	var out []Finding
	for _, d := range m.Artifacts.Defaults {
		if d.Err != nil {
			continue
		}
		out = append(out, batchWithinRebalance(m, d)...)
		out = append(out, atLeast(m, d, "idempotency", "retention", "lease",
			"A record purged before its lease ends lets a retry run the operation a second time")...)
		out = append(out, atLeast(m, d, "outbox", "max-backoff", "min-backoff",
			"The Relay's backoff grows from min-backoff up to max-backoff, so a lower ceiling caps it below its own floor")...)
	}
	return out
}

func batchWithinRebalance(m *project.Model, d project.Defaults) []Finding {
	records, okR := d.Lookup("kafka", "max-poll-records")
	timeout, okT := d.Lookup("kafka", "handler-timeout")
	n, errN := strconv.Atoi(records.Default())
	per, errP := time.ParseDuration(timeout.Default())
	if !okR || !okT || errN != nil || errP != nil || n <= 0 || per <= 0 {
		return nil
	}
	rebalance := defaultRebalanceTimeout
	if configured, ok := d.Lookup("kafka", "rebalance-timeout"); ok {
		var err error
		if rebalance, err = time.ParseDuration(configured.Default()); err != nil || rebalance <= 0 {
			return nil
		}
	}
	batch := time.Duration(n) * per
	if batch < rebalance {
		return nil
	}
	return []Finding{fileFinding(m, d.Path, timeout.Line,
		fmt.Sprintf("kafka.max-poll-records %d × kafka.handler-timeout %s is %s in %s", n, per, batch, d.Path),
		Guidance{
			Design: fmt.Sprintf("A batch that outlasts the %s rebalance timeout loses its partitions mid-batch, so its messages are delivered again", rebalance),
			Change: fmt.Sprintf("Lower max-poll-records to %d or handler-timeout below %s, or raise rebalance-timeout above %s", int((rebalance-1)/per), rebalance/time.Duration(n), batch),
		})}
}

func atLeast(m *project.Model, d project.Defaults, section, high, low, target string) []Finding {
	h, okH := d.Lookup(section, high)
	l, okL := d.Lookup(section, low)
	hv, errH := time.ParseDuration(h.Default())
	lv, errL := time.ParseDuration(l.Default())
	if !okH || !okL || errH != nil || errL != nil || hv >= lv {
		return nil
	}
	return []Finding{fileFinding(m, d.Path, h.Line,
		fmt.Sprintf("%s.%s %s is below %s.%s %s in %s", section, high, hv, section, low, lv, d.Path),
		Guidance{Design: target, Change: fmt.Sprintf("Raise %s to %s or more, or lower %s", high, lv, low)})}
}

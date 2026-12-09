package rules

import (
	"context"
	"go/token"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

// Severity is how a diagnostic affects the exit code: errors fail, warnings do not.
type Severity string

// Severities.
const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

// Stage is a rule's place in its lifecycle.
type Stage string

// Stages: a new rule is experimental for one minor version, then stable.
const (
	StageExperimental Stage = "experimental"
	StageStable       Stage = "stable"
	StageDeprecated   Stage = "deprecated"
)

// Mechanism is the engine mechanism that carries a rule.
type Mechanism string

// Mechanisms, as listed in docs/rules.md.
const (
	MechImport   Mechanism = "import"
	MechSymbol   Mechanism = "symbol"
	MechTag      Mechanism = "tag"
	MechRegistry Mechanism = "registry"
	MechTx       Mechanism = "tx"
	MechArtifact Mechanism = "artifact"
	MechCustom   Mechanism = "custom"
	MechBuf      Mechanism = "buf"
	MechNetwork  Mechanism = "network"
)

// Cost is what a rule needs loaded; the engine loads the union of the selected rules' costs.
type Cost string

// Costs, from cheapest to most expensive.
const (
	CostSyntax    Cost = "syntax"
	CostTypes     Cost = "types"
	CostSSA       Cost = "ssa"
	CostArtifacts Cost = "artifacts"
	CostNetwork   Cost = "network"
)

// Scope is where a rule runs: per package, or in the global phase of a full run.
type Scope string

// Scopes.
const (
	ScopePackage Scope = "package"
	ScopeGlobal  Scope = "global"
)

// Rule is a registered lint rule and its metadata.
type Rule struct {
	ID        string
	Checks    string
	Severity  Severity
	Stage     Stage
	Mechanism Mechanism
	Cost      Cost
	When      []project.Capability
	Scope     Scope
	Fix       bool
	Analyzer  func(*project.Model) *analysis.Analyzer
	Global    *Global
	Module    *Module
}

// Global is the global-phase part of a rule: it reads per-package facts, never source.
type Global struct {
	Facts func(*project.Model) *analysis.Analyzer
	Run   func(m *project.Model, facts []any) []Finding
}

// Module is the part of a global rule that checks the module as a whole, such as its requirements against the module proxy.
type Module struct {
	Run func(ctx context.Context, in ModuleInput) ([]Finding, error)
}

// ModuleInput is what a module check reads: the model and whether the change touches a module-relative file.
type ModuleInput struct {
	Model   *project.Model
	Changed func(file string) bool
}

// Finding is a global-phase diagnostic; an empty Severity means the rule's.
type Finding struct {
	Position token.Position
	Message  string
	Table    string
	Severity Severity
}

// Group returns the rule's group, the part of its ID before the slash.
func (r Rule) Group() string {
	group, _, _ := strings.Cut(r.ID, "/")
	return group
}

// Effective returns the severity a diagnostic of this rule carries now.
func (r Rule) Effective() Severity {
	return r.Report("")
}

// Report returns the severity a finding of severity s carries now, the rule's when s is empty; experimental and deprecated rules only warn.
func (r Rule) Report(s Severity) Severity {
	if r.Stage == StageExperimental || r.Stage == StageDeprecated {
		return SeverityWarning
	}
	if s == "" {
		return r.Severity
	}
	return s
}

// Active reports whether the service uses a capability the rule needs.
func (r Rule) Active(m *project.Model) bool {
	if len(r.When) == 0 {
		return true
	}
	for _, c := range r.When {
		if m.Has(c) {
			return true
		}
	}
	return false
}

// WhenText returns the rules.md "When" cell for the rule.
func (r Rule) WhenText() string {
	if len(r.When) == 0 {
		return "always"
	}
	parts := make([]string, len(r.When))
	for i, c := range r.When {
		parts[i] = string(c)
	}
	return strings.Join(parts, " or ")
}

// Guidance is the target state a diagnostic names and the change that reaches it.
type Guidance struct {
	Target string
	Change string
}

// Message joins a plain finding with its guidance into a diagnostic message.
func Message(found string, g Guidance) string {
	return found + ". " + g.Target + "; " + g.Change + "."
}

func analyzerName(id string) string {
	return strings.NewReplacer("/", "_", "-", "_").Replace(id)
}

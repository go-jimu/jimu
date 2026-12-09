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
//
// Engineering marks a rule with no domain abstraction behind it (tooling,
// hygiene, security, serialization); its diagnostics and explain document
// state the target state where the others name a design misfit and its
// DDD principle.
type Rule struct {
	ID          string
	Checks      string
	Severity    Severity
	Stage       Stage
	Mechanism   Mechanism
	Cost        Cost
	When        []project.Capability
	Scope       Scope
	Fix         bool
	Engineering bool
	Analyzer    func(*project.Model) *analysis.Analyzer
	Global      *Global
}

// Global is the global-phase part of a rule: it reads per-package facts and artifact facts, never source.
//
// Facts is optional: with it nil, a rule that has an Analyzer gets that
// Analyzer's results as facts (a partial run then keeps only the Analyzer),
// and a rule over artifacts alone gets nil facts. Command runs an external
// tool instead of Run; its error is an environment error (exit 2) and its
// warnings go to stderr.
type Global struct {
	Facts   func(*project.Model) *analysis.Analyzer
	Run     func(m *project.Model, facts []any) []Finding
	Command func(ctx context.Context, env Env) ([]Finding, []string, error)
}

// Env is what a Command runs against: the model, the git revision a change is compared with, and whether the change touches a module-relative file.
type Env struct {
	Model   *project.Model
	Base    string
	Changed func(file string) bool
}

// Finding is a global-phase diagnostic; Severity warning keeps a heuristic finding a warning when its rule is stable.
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
	if r.Stage == StageExperimental || r.Stage == StageDeprecated {
		return SeverityWarning
	}
	return r.Severity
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

// Guidance leads a diagnostic from its finding to a design change.
//
// Design names the abstraction the finding reveals as missing or misplaced,
// Principle the DDD principle behind the rule, and Change the design
// adjustment that resolves it. An engineering rule leaves Principle empty
// and states its target state in Design.
type Guidance struct {
	Design    string
	Principle string
	Change    string
}

// Message joins a plain finding with its guidance: "<found>. <Design>: <principle>. <Change>.".
func Message(found string, g Guidance) string {
	design := g.Design
	if g.Principle != "" {
		design += ": " + g.Principle
	}
	return found + ". " + design + ". " + g.Change + "."
}

func analyzerName(id string) string {
	return strings.NewReplacer("/", "_", "-", "_").Replace(id)
}

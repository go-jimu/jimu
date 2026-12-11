package rules

import (
	"context"
	"go/token"
	"slices"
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

// Kind is what a rule guards; it decides how the rule's diagnostics read and where its reason is documented.
type Kind string

// Kinds, as listed in docs/principles.md "Rule kinds".
const (
	KindDesign   Kind = "design"
	KindContract Kind = "contract"
	KindStyle    Kind = "style"
)

// GoDoc is a contract rule's go doc target: a package (an import path, or a module-relative path such as ./internal/pkg/runtime for a package the skeleton generates) and an optional symbol.
type GoDoc struct {
	Package string
	Symbol  string
}

// Command returns the go doc command that prints the target.
func (g GoDoc) Command() string {
	if g.Symbol == "" {
		return "go doc " + g.Package
	}
	return "go doc " + g.Package + " " + g.Symbol
}

// Scope is where a rule runs: per package, or in the global phase of a full run.
type Scope string

// Scopes.
const (
	ScopePackage Scope = "package"
	ScopeGlobal  Scope = "global"
)

// Rule is a registered lint rule and its metadata.
//
// Severity is fixed per rule: an error fails lint, a warning informs.
// Kind decides the diagnostic's shape: a design rule
// names a design misfit and its DDD principle and points at its explain
// section, a contract rule names the runtime consequence and points at
// GoDoc, and a style rule names the convention and its reason and points at
// its section of the style document.
type Rule struct {
	ID        string
	Checks    string
	Severity  Severity
	Mechanism Mechanism
	Cost      Cost
	When      []project.Capability
	Also      []project.Capability
	Scope     Scope
	Kind      Kind
	GoDoc     GoDoc
	GoDocIn   func(*project.Model) GoDoc
	Analyzer  func(*project.Model) *analysis.Analyzer
	Global    *Global
}

// Global is the global-phase part of a rule: it reads per-package facts and artifact facts, never source.
//
// Facts is optional: with it nil, a rule that has an Analyzer gets that
// Analyzer's results as facts (a partial run then keeps only the Analyzer),
// and a rule over artifacts alone gets nil facts. Command runs an external
// tool instead of Run; its error is an environment error (exit 2) that stops
// only this rule, reported after the other rules' findings, and its
// warnings go to stderr.
type Global struct {
	Facts   func(*project.Model) *analysis.Analyzer
	Run     func(m *project.Model, facts []any) []Finding
	Command func(ctx context.Context, env Env) ([]Finding, []string, error)
}

// Env is what a Command runs against: the model, the git revision a change is compared with, and whether the change touches a module-relative file, with Changed nil when the changed files are unknown.
//
// NewEnv also gives the run one module-proxy answer that the health rules
// share; an Env built as a literal queries the proxy per rule.
type Env struct {
	Model   *project.Model
	Base    string
	Changed func(file string) bool

	proxy *proxyQuery
}

// NewEnv returns the Env of one run.
func NewEnv(m *project.Model, base string, changed func(file string) bool) Env {
	return Env{Model: m, Base: base, Changed: changed, proxy: &proxyQuery{}}
}

// Finding is a global-phase diagnostic; the lint driver gives it its rule's ID and severity.
type Finding struct {
	Position token.Position
	Message  string
	Table    string
	See      string
}

// Group returns the rule's group, the part of its ID before the slash.
func (r Rule) Group() string {
	group, _, _ := strings.Cut(r.ID, "/")
	return group
}

// Active reports whether the service uses one capability of When, when there are any, and every capability of Also.
func (r Rule) Active(m *project.Model) bool {
	for _, c := range r.Also {
		if !m.Has(c) {
			return false
		}
	}
	return len(r.When) == 0 || slices.ContainsFunc(r.When, m.Has)
}

// WhenText returns the rules.md "When" cell for the rule: the capabilities of When joined by "or", then each of Also after "and".
func (r Rule) WhenText() string {
	if len(r.When) == 0 && len(r.Also) == 0 {
		return "always"
	}
	parts := make([]string, len(r.When))
	for i, c := range r.When {
		parts[i] = string(c)
	}
	text := strings.Join(parts, " or ")
	for _, c := range r.Also {
		if text != "" {
			text += " and "
		}
		text += string(c)
	}
	return text
}

// See returns where a diagnostic of the rule points for its reason in the service m: the go doc target of a contract rule, which GoDocIn picks when the service decides it, else its explain section.
func (r Rule) See(m *project.Model) string {
	switch {
	case r.Kind != KindContract:
		return "go tool jimu explain " + r.ID
	case r.GoDocIn != nil && m != nil:
		return r.GoDocIn(m).Command()
	}
	return r.GoDoc.Command()
}

// Guidance leads a diagnostic from its finding to a change.
//
// For a design rule, Design names the abstraction the finding reveals as
// missing or misplaced, Principle the DDD principle behind the rule, and
// Change the design adjustment that resolves it. A contract rule leaves
// Principle empty and states the runtime consequence in Design; a style
// rule leaves it empty and states the convention and its reason.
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

package lint

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"time"

	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/rules"
)

// ExemptionFileName is the name of the exemption file at the module root.
const ExemptionFileName = "jimu.lint.json"

// Config selects what a lint run checks.
type Config struct {
	Dir           string
	Patterns      []string
	Rules         []rules.Rule
	Registry      []rules.Rule
	ExemptionFile string
	Now           time.Time
	Changes       *Changes
	Base          string
	Fix           bool
	CacheDir      string
	Version       string
}

// Changes lists the module-relative files a change touches; a nil *Changes means they are unknown.
type Changes struct {
	Files []string
}

// Diagnostic is one finding of a rule, positioned relative to the module root.
type Diagnostic struct {
	Rule     string
	Severity rules.Severity
	File     string
	Line     int
	Column   int
	Message  string
	Symbol   string
	Table    string
	edits    []edit
}

// Result is the outcome of a lint run.
type Result struct {
	Full        bool
	Rules       int
	Diagnostics []Diagnostic
	Problems    []Problem
	Applied     int
	Warnings    []string
	LoadErrors  []string
	Fixed       int
	Analysed    []string
	Cached      []string
}

// Failed reports whether the run found an error-severity diagnostic, an exemption problem or a package that failed to load.
func (r *Result) Failed() bool {
	if len(r.LoadErrors) > 0 {
		return true
	}
	for _, d := range r.Diagnostics {
		if d.Severity == rules.SeverityError {
			return true
		}
	}
	for _, p := range r.Problems {
		if p.Severity == rules.SeverityError {
			return true
		}
	}
	return false
}

// Run loads the packages, runs the selected rules and applies the exemptions.
func Run(ctx context.Context, cfg Config) (*Result, error) {
	if cfg.Registry == nil {
		cfg.Registry = rules.All()
	}
	if cfg.Rules == nil {
		cfg.Rules = cfg.Registry
	}
	if cfg.Now.IsZero() {
		cfg.Now = time.Now()
	}
	l, err := project.List(ctx, project.Config{Dir: cfg.Dir, Patterns: cfg.Patterns})
	if err != nil {
		return nil, err
	}
	if cfg.ExemptionFile == "" {
		cfg.ExemptionFile = filepath.Join(l.Model.Root, ExemptionFileName)
	}
	exemptions, err := ReadExemptions(cfg.ExemptionFile, cfg.Registry)
	if err != nil {
		return nil, err
	}
	res := &Result{Full: isFull(cfg, l.Model.Root)}
	if res.Full && cfg.Changes == nil && os.Getenv("CI") == "true" {
		if err := unjudgedExpiry(exemptions, selectedIDs(cfg.Rules), cfg.Now, cfg.Base); err != nil {
			return nil, err
		}
	}
	active := activeRules(cfg.Rules, l.Model, res.Full)
	res.Rules = len(active)
	res.Warnings = append(renameNotices(exemptions, cfg.Registry), unknownBuildTags(l.Model.Root, l.Units)...)
	mode := loadMode(active)
	pl := newPlan(l.Model, active)
	env := rules.Env{Model: l.Model, Base: cfg.Base, Changed: func(file string) bool {
		return cfg.Changes != nil && slices.Contains(cfg.Changes.Files, file)
	}}
	out, err := analyze(ctx, l, mode, pl, openStore(cfg, pl, mode, l.Model), env)
	if err != nil {
		return nil, err
	}
	for _, e := range project.MergeErrors(l.Errors, out.errors) {
		res.LoadErrors = append(res.LoadErrors, e.Error())
	}
	res.Warnings = append(res.Warnings, out.warnings...)
	res.Analysed, res.Cached = out.analysed, out.cached
	diags := out.diags
	sortDiagnostics(diags)
	res.Diagnostics, res.Problems, res.Applied = applyExemptions(diags, exemptions, selectedIDs(cfg.Rules), res.Full, cfg.Now, cfg.Changes)
	if cfg.Fix {
		return fixAndRelint(ctx, cfg, res)
	}
	return res, nil
}

func fixAndRelint(ctx context.Context, cfg Config, res *Result) (*Result, error) {
	fixed, err := applyFixes(res.Diagnostics)
	if err != nil || fixed == 0 {
		return res, err
	}
	cfg.Fix = false
	after, err := Run(ctx, cfg)
	if err != nil {
		return nil, err
	}
	after.Fixed = fixed
	return after, nil
}

func isFull(cfg Config, root string) bool {
	if len(cfg.Patterns) != 1 || cfg.Patterns[0] != "./..." {
		return false
	}
	return samePath(cfg.Dir, root)
}

func samePath(a, b string) bool {
	ra, err1 := filepath.EvalSymlinks(a)
	rb, err2 := filepath.EvalSymlinks(b)
	if err1 != nil || err2 != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	fa, err1 := os.Stat(ra)
	fb, err2 := os.Stat(rb)
	return err1 == nil && err2 == nil && os.SameFile(fa, fb)
}

func activeRules(selected []rules.Rule, m *project.Model, full bool) []rules.Rule {
	var out []rules.Rule
	for _, r := range selected {
		if r.Scope == rules.ScopeGlobal && !full {
			if r.Analyzer == nil {
				continue
			}
			r.Global = nil
		}
		if r.Active(m) {
			out = append(out, r)
		}
	}
	return out
}

func selectedIDs(selected []rules.Rule) map[string]bool {
	ids := make(map[string]bool, len(selected))
	for _, r := range selected {
		ids[r.ID] = true
	}
	return ids
}

func loadMode(selected []rules.Rule) project.Mode {
	for _, r := range selected {
		if r.Cost == rules.CostTypes || r.Cost == rules.CostSSA {
			return project.ModeTypes
		}
	}
	return project.ModeSyntax
}

func sortDiagnostics(diags []Diagnostic) {
	sort.SliceStable(diags, func(i, j int) bool {
		a, b := diags[i], diags[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Column != b.Column {
			return a.Column < b.Column
		}
		return a.Rule < b.Rule
	})
}

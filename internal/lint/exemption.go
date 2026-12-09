package lint

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/go-jimu/jimu/internal/rules"
)

const dateLayout = "2006-01-02"

// Exemption is one entry of jimu.lint.json: a team decision to accept count diagnostics of a rule in a scope.
type Exemption struct {
	Rule   string `json:"rule"`
	Scope  string `json:"scope"`
	Count  int    `json:"count"`
	Reason string `json:"reason"`
	Until  string `json:"until,omitempty"`

	scope   scope
	until   time.Time
	renamed string
}

type scopeKind int

const (
	scopePackage scopeKind = iota
	scopeFile
	scopeSymbol
	scopeTable
)

type scope struct {
	kind   scopeKind
	file   string
	name   string
	pkgDir string
}

// ExemptionError reports an exemption file that jimu cannot accept; the CLI exits 2 on it.
type ExemptionError struct {
	File   string
	Issues []string
}

func (e *ExemptionError) Error() string {
	return e.File + ": " + strings.Join(e.Issues, "; ")
}

var ruleID = regexp.MustCompile(`^[a-z][a-z0-9]*/[a-z][a-z0-9-]*$`)

// ReadExemptions reads and validates the exemption file; a missing file means no exemptions.
func ReadExemptions(file string, registry []rules.Rule) ([]Exemption, error) {
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, &ExemptionError{File: file, Issues: []string{err.Error()}}
	}
	exemptions, issues := ParseExemptions(data, registry)
	if len(issues) > 0 {
		return nil, &ExemptionError{File: file, Issues: issues}
	}
	return exemptions, nil
}

// ParseExemptions decodes and validates exemption file content, returning every issue it finds.
func ParseExemptions(data []byte, registry []rules.Rule) ([]Exemption, []string) {
	var doc struct {
		Exemptions []Exemption `json:"exemptions"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return nil, []string{"the file is a JSON object with an \"exemptions\" array (" + err.Error() + ")"}
	}
	var issues []string
	for i := range doc.Exemptions {
		e := &doc.Exemptions[i]
		for _, issue := range e.validate(registry) {
			issues = append(issues, fmt.Sprintf("exemptions[%d]: %s", i, issue))
		}
	}
	return doc.Exemptions, issues
}

func (e *Exemption) validate(registry []rules.Rule) []string {
	var issues []string
	r, known := rules.Find(registry, e.Rule)
	switch {
	case !ruleID.MatchString(e.Rule) || !known:
		issues = append(issues, fmt.Sprintf("rule %q names a registered rule ID; pick one from go tool jimu explain", e.Rule))
	case r.Group() == "contract":
		issues = append(issues, e.Rule+" takes no exemptions. A breaking contract change ships as a new package version (v2); move the change into a v2 package and delete this entry")
	case r.ID != e.Rule:
		e.renamed, e.Rule = e.Rule, r.ID
	}
	s, err := parseScope(e.Scope)
	if err != nil {
		issues = append(issues, err.Error())
	}
	e.scope = s
	if e.Count < 1 {
		issues = append(issues, "count is the number of diagnostics the entry accepts, 1 or more")
	}
	if strings.TrimSpace(e.Reason) == "" {
		issues = append(issues, "reason records why the team accepts the diagnostics; add one")
	}
	if e.Until != "" {
		t, err := time.Parse(dateLayout, e.Until)
		if err != nil {
			issues = append(issues, fmt.Sprintf("until %q is a date in YYYY-MM-DD form", e.Until))
		}
		e.until = t
	}
	return issues
}

func renameNotices(exemptions []Exemption, registry []rules.Rule) []string {
	var notices []string
	for i, e := range exemptions {
		if r, ok := rules.Find(registry, e.Rule); ok && e.renamed != "" {
			notices = append(notices, fmt.Sprintf("%s exemptions[%d]: %s", ExemptionFileName, i, rules.Renamed(e.renamed, r)))
		}
	}
	return notices
}

func parseScope(s string) (scope, error) {
	bad := fmt.Errorf("scope %q is a module-relative package directory, file (.go), file:Symbol, or table:<name>", s)
	if s == "" || strings.HasPrefix(s, "/") || strings.HasPrefix(s, "./") || strings.Contains(s, `\`) {
		return scope{}, bad
	}
	if name, ok := strings.CutPrefix(s, "table:"); ok {
		if name == "" {
			return scope{}, bad
		}
		return scope{kind: scopeTable, name: name}, nil
	}
	if file, sym, ok := strings.Cut(s, ".go:"); ok {
		if sym == "" || path.Clean(file+".go") != file+".go" {
			return scope{}, bad
		}
		return scope{kind: scopeSymbol, file: file + ".go", name: sym}, nil
	}
	if path.Clean(s) != s {
		return scope{}, bad
	}
	if strings.HasSuffix(s, ".go") {
		return scope{kind: scopeFile, file: s}, nil
	}
	return scope{kind: scopePackage, pkgDir: s}, nil
}

func (s scope) matches(d Diagnostic) bool {
	switch s.kind {
	case scopeTable:
		return d.Table == s.name
	case scopeSymbol:
		return d.File == s.file && d.Symbol == s.name
	case scopeFile:
		return d.File == s.file
	default:
		return path.Dir(d.File) == s.pkgDir
	}
}

func (s scope) touchedBy(files []string) bool {
	for _, f := range files {
		switch s.kind {
		case scopeTable:
			if strings.HasPrefix(f, "migrations/") {
				return true
			}
		case scopeSymbol, scopeFile:
			if f == s.file {
				return true
			}
		default:
			if path.Dir(f) == s.pkgDir {
				return true
			}
		}
	}
	return false
}

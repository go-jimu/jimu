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

	scope scope
	until time.Time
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
	validScope := make([]bool, len(doc.Exemptions))
	for i := range doc.Exemptions {
		e := &doc.Exemptions[i]
		entryIssues, ok := e.validate(registry)
		validScope[i] = ok
		for _, issue := range entryIssues {
			issues = append(issues, fmt.Sprintf("exemptions[%d]: %s", i, issue))
		}
	}
	for i := range doc.Exemptions {
		if !validScope[i] {
			continue
		}
		for j := i + 1; j < len(doc.Exemptions); j++ {
			if !validScope[j] || doc.Exemptions[i].Rule != doc.Exemptions[j].Rule {
				continue
			}
			if doc.Exemptions[i].scope.overlaps(doc.Exemptions[j].scope) {
				issues = append(issues, fmt.Sprintf("exemptions[%d]: scope %q overlaps exemptions[%d] (%q) for rule %s; keep one entry per non-overlapping scope", j, doc.Exemptions[j].Scope, i, doc.Exemptions[i].Scope, doc.Exemptions[j].Rule))
			}
		}
	}
	return doc.Exemptions, issues
}

func (e *Exemption) validate(registry []rules.Rule) ([]string, bool) {
	var issues []string
	r, known := rules.Find(registry, e.Rule)
	switch {
	case !ruleID.MatchString(e.Rule) || !known:
		group, _, _ := strings.Cut(e.Rule, "/")
		issues = append(issues, fmt.Sprintf("rule %q matches no registered rule ID; rules renamed or split in a jimu release take new IDs, which jimu's CHANGELOG.md lists; go tool jimu explain %s lists the current IDs of that group, and go tool jimu explain lists the groups", e.Rule, group))
	case r.Group() == "contract":
		issues = append(issues, e.Rule+" takes no exemptions. A breaking contract change ships as a new package version (v2); move the change into a v2 package and delete this entry")
	}
	s, err := parseScope(e.Scope)
	scopeOK := err == nil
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
	return issues, scopeOK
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

func (s scope) overlaps(other scope) bool {
	if s.kind == scopeTable || other.kind == scopeTable {
		return s.kind == other.kind && s.name == other.name
	}
	if s.kind == scopePackage && other.kind == scopePackage {
		return s.pkgDir == other.pkgDir
	}
	if s.kind == scopePackage {
		return path.Dir(other.file) == s.pkgDir
	}
	if other.kind == scopePackage {
		return path.Dir(s.file) == other.pkgDir
	}
	if s.file != other.file {
		return false
	}
	if s.kind == scopeFile || other.kind == scopeFile {
		return true
	}
	return s.name == other.name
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

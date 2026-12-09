package lint

import (
	"fmt"
	"time"

	"github.com/go-jimu/jimu/internal/rules"
)

// Problem is a finding about an exemption entry rather than about the code.
type Problem struct {
	Index    int
	Rule     string
	Scope    string
	Severity rules.Severity
	Message  string
}

func applyExemptions(diags []Diagnostic, exemptions []Exemption, selected map[string]bool, full bool, now time.Time, changes *Changes) ([]Diagnostic, []Problem, int) {
	hits := make([][]int, len(exemptions))
	owner := make([]int, len(diags))
	for i, d := range diags {
		owner[i] = -1
		for j, e := range exemptions {
			if e.Rule == d.Rule && e.scope.matches(d) {
				owner[i] = j
				hits[j] = append(hits[j], i)
				break
			}
		}
	}
	var (
		problems []Problem
		applied  int
		overflow = make([]bool, len(exemptions))
	)
	for j, e := range exemptions {
		if !selected[e.Rule] {
			continue
		}
		if full {
			if p, ok := check(j, e, len(hits[j]), now, changes); ok {
				problems = append(problems, p)
				overflow[j] = len(hits[j]) > e.Count
			}
		}
		if len(hits[j]) > 0 && !overflow[j] {
			applied++
		}
	}
	var kept []Diagnostic
	for i, d := range diags {
		if owner[i] < 0 || overflow[owner[i]] {
			kept = append(kept, d)
		}
	}
	return kept, problems, applied
}

func check(index int, e Exemption, hits int, now time.Time, changes *Changes) (Problem, bool) {
	p := Problem{Index: index, Rule: e.Rule, Scope: e.Scope, Severity: rules.SeverityError}
	subject := fmt.Sprintf("exemption for %s at %s", e.Rule, e.Scope)
	switch {
	case hits == 0:
		p.Message = rules.Message(subject+" matches no diagnostic", rules.Guidance{
			Target: "Every exemption covers a current diagnostic",
			Change: "delete this entry from " + ExemptionFileName,
		})
	case hits > e.Count:
		p.Message = rules.Message(fmt.Sprintf("%s covers %d diagnostics and its count is %d", subject, hits, e.Count), rules.Guidance{
			Target: "An exemption covers exactly the diagnostics the team accepted",
			Change: "fix the new diagnostics in the scope, or raise count with a reason that covers them",
		})
	case !e.until.IsZero() && now.After(e.until.AddDate(0, 0, 1)):
		touched := changes != nil && e.scope.touchedBy(changes.Files)
		found := fmt.Sprintf("%s expired on %s", subject, e.Until)
		if touched {
			found += " and this change touches its scope"
		} else {
			p.Severity = rules.SeverityWarning
		}
		p.Message = rules.Message(found, rules.Guidance{
			Target: "Code in an expired exemption's scope meets the rule",
			Change: "fix the diagnostics in the scope and delete the entry, or record a new until date with its reason",
		})
	default:
		return Problem{}, false
	}
	return p, true
}

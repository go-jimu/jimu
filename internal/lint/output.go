package lint

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/go-jimu/jimu/internal/rules"
)

// ExplainCommand is the command a diagnostic points at for its rule's full explanation.
const ExplainCommand = "go tool jimu explain"

// WriteText writes the diagnostics, exemption problems and a summary line for people and agents.
func WriteText(w io.Writer, res *Result) {
	for _, d := range res.Diagnostics {
		fmt.Fprintf(w, "%s [%s]: %s:%d:%d: %s See %s %s.\n", d.Rule, d.Severity, d.File, d.Line, d.Column, d.Message, ExplainCommand, d.Rule)
	}
	for _, p := range res.Problems {
		fmt.Fprintf(w, "%s: exemptions[%d] [%s]: %s See %s workflow.\n", ExemptionFileName, p.Index, p.Severity, p.Message, ExplainCommand)
	}
	if res.Fixed > 0 {
		fmt.Fprintf(w, "fixed %d %s with safe fixes; the results below are from linting again.\n", res.Fixed, plural(res.Fixed, "diagnostic"))
	}
	errs, warns := res.counts()
	if res.Full {
		fmt.Fprintf(w, "full run: %d rules, %d errors, %d warnings, %d exemptions applied.\n", res.Rules, errs, warns, res.Applied)
		return
	}
	fmt.Fprintf(w, "partial run: %d rules, %d errors, %d warnings; cross-package rules and exemption checks run on a full run, %s from the module root.\n",
		res.Rules, errs, warns, "go tool jimu lint ./...")
}

type jsonDiagnostic struct {
	Rule     string         `json:"rule"`
	Severity rules.Severity `json:"severity"`
	File     string         `json:"file"`
	Line     int            `json:"line"`
	Column   int            `json:"column"`
	Message  string         `json:"message"`
	Symbol   string         `json:"symbol,omitempty"`
	Table    string         `json:"table,omitempty"`
	Explain  string         `json:"explain"`
}

type jsonProblem struct {
	Index    int            `json:"index"`
	Rule     string         `json:"rule"`
	Scope    string         `json:"scope"`
	Severity rules.Severity `json:"severity"`
	Message  string         `json:"message"`
}

type jsonResult struct {
	Run         string           `json:"run"`
	Rules       int              `json:"rules"`
	Fixed       int              `json:"fixed"`
	Errors      int              `json:"errors"`
	Warnings    int              `json:"warnings"`
	Diagnostics []jsonDiagnostic `json:"diagnostics"`
	Exemptions  struct {
		Applied  int           `json:"applied"`
		Problems []jsonProblem `json:"problems"`
	} `json:"exemptions"`
}

// WriteJSON writes the result as one JSON object.
func WriteJSON(w io.Writer, res *Result) error {
	out := jsonResult{Run: "partial", Rules: res.Rules, Fixed: res.Fixed, Diagnostics: []jsonDiagnostic{}}
	if res.Full {
		out.Run = "full"
	}
	out.Errors, out.Warnings = res.counts()
	for _, d := range res.Diagnostics {
		out.Diagnostics = append(out.Diagnostics, jsonDiagnostic{
			Rule: d.Rule, Severity: d.Severity, File: d.File, Line: d.Line, Column: d.Column,
			Message: d.Message, Symbol: d.Symbol, Table: d.Table, Explain: ExplainCommand + " " + d.Rule,
		})
	}
	out.Exemptions.Applied = res.Applied
	out.Exemptions.Problems = []jsonProblem{}
	for _, p := range res.Problems {
		out.Exemptions.Problems = append(out.Exemptions.Problems, jsonProblem(p))
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

func (r *Result) counts() (errs, warns int) {
	for _, d := range r.Diagnostics {
		if d.Severity == rules.SeverityError {
			errs++
		} else {
			warns++
		}
	}
	for _, p := range r.Problems {
		if p.Severity == rules.SeverityError {
			errs++
		} else {
			warns++
		}
	}
	return errs, warns
}

func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

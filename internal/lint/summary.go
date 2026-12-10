package lint

import (
	"cmp"
	"fmt"
	"io"
	"path"
	"slices"
	"text/tabwriter"

	"github.com/go-jimu/jimu/internal/rules"
)

type summaryGroup struct {
	rule     string
	severity rules.Severity
	kind     rules.Kind
	dir      string
	count    int
	first    Diagnostic
}

var kindOrder = map[rules.Kind]int{rules.KindDesign: 0, rules.KindContract: 1, rules.KindStyle: 2}

// WriteSummary writes one line per rule and directory with its count and first location, errors and design rules first, then what WriteText writes after the diagnostics.
func WriteSummary(w io.Writer, res *Result) {
	groups := summarise(res.Diagnostics)
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, g := range groups {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%s:%d\n", g.severity, g.rule, g.dir, g.count, g.first.File, g.first.Line)
	}
	_ = tw.Flush()
	if len(groups) > 0 {
		fmt.Fprintln(w, "each line is a rule in a directory, with its count and first finding; go tool jimu lint --rules <rule> <directory> lists them.")
	}
	writeTail(w, res)
}

func summarise(diagnostics []Diagnostic) []summaryGroup {
	type key struct{ rule, dir string }
	index := map[key]int{}
	var groups []summaryGroup
	for _, d := range diagnostics {
		k := key{d.Rule, path.Dir(d.File)}
		i, ok := index[k]
		if !ok {
			i = len(groups)
			index[k] = i
			r, _ := rules.Lookup(d.Rule)
			groups = append(groups, summaryGroup{rule: d.Rule, severity: d.Severity, kind: r.Kind, dir: "./" + path.Clean(k.dir), first: d})
		}
		groups[i].count++
	}
	slices.SortStableFunc(groups, func(a, b summaryGroup) int {
		return cmp.Or(
			cmp.Compare(severityOrder(a.severity), severityOrder(b.severity)),
			cmp.Compare(kindOrder[a.kind], kindOrder[b.kind]),
			cmp.Compare(b.count, a.count),
			cmp.Compare(a.rule, b.rule),
			cmp.Compare(a.dir, b.dir),
		)
	})
	return groups
}

func severityOrder(s rules.Severity) int {
	if s == rules.SeverityError {
		return 0
	}
	return 1
}

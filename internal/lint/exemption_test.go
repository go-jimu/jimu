package lint_test

import (
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/lint"
	"github.com/go-jimu/jimu/internal/rules"
)

func TestParseExemptionsReportsEveryIssue(t *testing.T) {
	tests := []struct {
		name  string
		entry string
		want  string
	}{
		{"valid package scope", `{"rule":"arch/layer-direction","scope":"internal/business/order/application","count":1,"reason":"r"}`, ""},
		{"valid symbol scope", `{"rule":"arch/layer-direction","scope":"a/b.go:T.M","count":1,"reason":"r","until":"2027-06-30"}`, ""},
		{"valid table scope", `{"rule":"arch/layer-direction","scope":"table:order","count":1,"reason":"r"}`, ""},
		{"contract rule", `{"rule":"contract/breaking","scope":"proto","count":1,"reason":"r"}`, "contract/breaking takes no exemptions"},
		{"unknown rule", `{"rule":"arch/nope","scope":"a","count":1,"reason":"r"}`, `rule "arch/nope" matches no registered rule ID; rules renamed or split in a jimu release take new IDs, which jimu's CHANGELOG.md lists; go tool jimu explain arch lists`},
		{"missing reason", `{"rule":"arch/layer-direction","scope":"a","count":1}`, "reason records why"},
		{"zero count", `{"rule":"arch/layer-direction","scope":"a","reason":"r"}`, "count is the number of diagnostics"},
		{"absolute scope", `{"rule":"arch/layer-direction","scope":"/a","count":1,"reason":"r"}`, "is a module-relative package directory"},
		{"bad date", `{"rule":"arch/layer-direction","scope":"a","count":1,"reason":"r","until":"30/06/2027"}`, "is a date in YYYY-MM-DD form"},
		{"unknown field", `{"rule":"arch/layer-direction","scope":"a","count":1,"reason":"r","owner":"me"}`, "JSON object"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, issues := lint.ParseExemptions([]byte(`{"exemptions":[`+tt.entry+`]}`), rules.All())
			got := strings.Join(issues, "\n")
			if tt.want == "" && got != "" || !strings.Contains(got, tt.want) {
				t.Errorf("issues = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseExemptionsRejectsOverlappingScopes(t *testing.T) {
	tests := []struct {
		name    string
		entries string
		want    string
	}{
		{
			"package and file overlap",
			`{"rule":"arch/layer-direction","scope":"internal/business/order/application","count":1,"reason":"r"},{"rule":"arch/layer-direction","scope":"internal/business/order/application/a.go","count":1,"reason":"r"}`,
			"overlaps exemptions[0]",
		},
		{
			"file and symbol overlap",
			`{"rule":"arch/layer-direction","scope":"a/b.go","count":1,"reason":"r"},{"rule":"arch/layer-direction","scope":"a/b.go:T.M","count":1,"reason":"r"}`,
			"overlaps exemptions[0]",
		},
		{
			"duplicate table overlap",
			`{"rule":"schema/table-owner","scope":"table:orders","count":1,"reason":"r"},{"rule":"schema/table-owner","scope":"table:orders","count":1,"reason":"r"}`,
			"overlaps exemptions[0]",
		},
		{
			"different rules may share a scope",
			`{"rule":"arch/layer-direction","scope":"a/b.go","count":1,"reason":"r"},{"rule":"arch/domain-denylist","scope":"a/b.go","count":1,"reason":"r"}`,
			"",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, issues := lint.ParseExemptions([]byte(`{"exemptions":[`+tt.entries+`]}`), rules.All())
			got := strings.Join(issues, "\n")
			if tt.want == "" && got != "" || !strings.Contains(got, tt.want) {
				t.Errorf("issues = %q, want %q", got, tt.want)
			}
		})
	}
}

package rules

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/go-jimu/jimu/internal/project"
)

var protoLayout = Rule{
	ID:        "proto/layout-and-no-internal",
	Checks:    "local contracts live under `proto/<ctx>/{private,public,integration,task}/v<N>` with `go_package` under `<module>/gen`; `gen/` holds only generated code",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechArtifact,
	Cost:      CostArtifacts,
	When:      []project.Capability{project.CapLocalContracts},
	Scope:     ScopeGlobal,
	Global:    artifactGlobal(checkProtoLayout),
}

var publicNoSecretFields = Rule{
	ID:        "proto/public-no-secret-fields",
	Checks:    "public contracts expose what callers may see; `password`, `secret` and `token` fields belong to private contracts",
	Severity:  SeverityWarning,
	Stage:     StageExperimental,
	Mechanism: MechArtifact,
	Cost:      CostArtifacts,
	When:      []project.Capability{project.CapLocalContracts},
	Scope:     ScopeGlobal,
	Global:    artifactGlobal(checkPublicNoSecretFields),
}

var (
	contractPath = regexp.MustCompile(`^proto/([a-z][a-z0-9_]*)/(private|public|integration|task)/(v[0-9]+)/[^/]+\.proto$`)
	layoutTarget = "Local contracts live in proto/<ctx>/<private|public|integration|task>/v<N>, with the matching proto package and a go_package under <module>/gen"
)

func checkProtoLayout(m *project.Model) []Finding {
	var out []Finding
	for _, f := range m.Artifacts.Protos {
		if project.IsThirdParty(f.Package) {
			continue
		}
		if f.Err != nil {
			out = append(out, parseErrorFinding(m, f.Path, f.Err, Guidance{Target: "Proto files are complete text", Change: "close the string or comment that the reported line opens"}))
		}
		match := contractPath.FindStringSubmatch(f.Path)
		if match == nil {
			out = append(out, fileFinding(m, f.Path, max(f.PackageLine, 1), fmt.Sprintf("%s sits outside proto/<ctx>/<audience>/v<N>", f.Path),
				Guidance{Target: layoutTarget, Change: layoutChange(f)}))
			continue
		}
		dir := strings.Join(match[1:4], "/")
		if want := strings.Join(match[1:4], "."); f.Package != want {
			out = append(out, fileFinding(m, f.Path, max(f.PackageLine, 1), fmt.Sprintf("%s declares package %q", f.Path, f.Package),
				Guidance{Target: layoutTarget, Change: fmt.Sprintf("declare package %s", want)}))
		}
		goPkg, _, _ := strings.Cut(f.GoPackage, ";")
		if want := m.Module + "/gen/" + dir; goPkg != want {
			out = append(out, fileFinding(m, f.Path, max(f.GoPackageLine, f.PackageLine, 1), fmt.Sprintf("%s has go_package %q", f.Path, f.GoPackage),
				Guidance{Target: layoutTarget, Change: fmt.Sprintf("set option go_package to the import path %s and, after the semicolon, the package name %s", want, strings.ReplaceAll(dir, "/", ""))}))
		}
	}
	for _, g := range m.Artifacts.Gen {
		if g.Generated {
			continue
		}
		out = append(out, fileFinding(m, g.Path, 1, g.Path+" has no generated-code header", Guidance{
			Target: "The gen/ directory holds only buf generate output, and hand-written code lives in the context that uses the contract",
			Change: "move the code into that context's transport or infrastructure package, then rerun buf generate",
		}))
	}
	return out
}

func layoutChange(f project.ProtoFile) string {
	parts := strings.Split(f.Package, ".")
	if len(parts) == 3 && parts[1] == "internal" {
		return fmt.Sprintf("move it to proto/%s/private/%s and rename the package %s.private.%s", parts[0], parts[2], parts[0], parts[2])
	}
	return "move the file to proto/<ctx>/<audience>/v<N> and name its package <ctx>.<audience>.v<N>"
}

var (
	secretWords = map[string]bool{"password": true, "passwd": true, "secret": true, "token": true, "credential": true, "credentials": true}
	pageTokens  = map[string]bool{"page_token": true, "next_page_token": true, "prev_page_token": true, "previous_page_token": true}
)

func checkPublicNoSecretFields(m *project.Model) []Finding {
	var out []Finding
	for _, f := range m.Artifacts.Protos {
		parts := strings.Split(f.Package, ".")
		if len(parts) < 2 || parts[1] != "public" {
			continue
		}
		for _, field := range f.Fields {
			if !secretField(field.Name) {
				continue
			}
			out = append(out, fileFinding(m, f.Path, field.Line, fmt.Sprintf("public contract field %s.%s names a secret", field.Message, field.Name), Guidance{
				Target: "Public contracts carry what callers outside the service may see, and secrets stay in private contracts or the service",
				Change: fmt.Sprintf("move %s to a private contract, or return a derived value such as a masked hint or an expiry", field.Name),
			}))
		}
	}
	return out
}

func secretField(name string) bool {
	lower := strings.ToLower(name)
	if pageTokens[lower] {
		return false
	}
	for _, w := range strings.Split(lower, "_") {
		if secretWords[w] {
			return true
		}
	}
	return false
}

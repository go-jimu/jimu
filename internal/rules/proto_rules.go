package rules

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/go-jimu/jimu/internal/project"
)

var protoLayout = Rule{
	ID:        "proto/layout-and-no-internal",
	Kind:      KindDesign,
	Checks:    "local contracts live under `proto/<ctx>/{private,public,integration,task}/v<N>` with `go_package` under the generated-code root `buf.gen.yaml` names, followed by `<ctx>/<audience>/v<N>`; that root holds only generated code",
	Severity:  SeverityError,
	Mechanism: MechArtifact,
	Cost:      CostArtifacts,
	When:      []project.Capability{project.CapLocalContracts},
	Scope:     ScopeGlobal,
	Global:    artifactGlobal(checkProtoLayout),
}

var publicNoSecretFields = Rule{
	ID:        "proto/public-no-secret-fields",
	Kind:      KindDesign,
	Checks:    "public contracts expose what callers may see; `password`, `secret` and `token` fields belong to private contracts, except a credential a response issues to its own caller",
	Severity:  SeverityWarning,
	Mechanism: MechArtifact,
	Cost:      CostArtifacts,
	When:      []project.Capability{project.CapLocalContracts},
	Scope:     ScopeGlobal,
	Global:    artifactGlobal(checkPublicNoSecretFields),
}

var (
	contractPath = regexp.MustCompile(`^proto/([a-z][a-z0-9_]*)/(private|public|integration|task)/(v[0-9]+)/[^/]+\.proto$`)
	layoutDesign = "The contract sits outside its context, audience and version, so its owner and readers are unclear"
)

const layoutPrinciple = "each context publishes its language in proto/<ctx>/<private|public|integration|task>/v<N>, generated below the root buf.gen.yaml names"

func checkProtoLayout(m *project.Model) []Finding {
	var out []Finding
	for _, f := range m.Artifacts.Protos {
		if project.IsThirdParty(f.Package) {
			continue
		}
		if f.Err != nil {
			out = append(out, parseErrorFinding(m, f.Path, f.Err, Guidance{
				Design:    "The contract file is incomplete text, so its published language is unreadable",
				Principle: layoutPrinciple,
				Change:    "Close the string or comment that the reported line opens",
			}))
		}
		match := contractPath.FindStringSubmatch(f.Path)
		if match == nil {
			out = append(out, fileFinding(m, f.Path, max(f.PackageLine, 1), fmt.Sprintf("%s sits outside proto/<ctx>/<audience>/v<N>", f.Path),
				Guidance{Design: layoutDesign, Principle: layoutPrinciple, Change: layoutChange(f)}))
			continue
		}
		dir := strings.Join(match[1:4], "/")
		if want := strings.Join(match[1:4], "."); f.Package != want {
			out = append(out, fileFinding(m, f.Path, max(f.PackageLine, 1), fmt.Sprintf("%s declares package %q", f.Path, f.Package),
				Guidance{Design: layoutDesign, Principle: layoutPrinciple, Change: fmt.Sprintf("Declare package %s", want)}))
		}
		goPkg, _, _ := strings.Cut(f.GoPackage, ";")
		if want := m.Module + "/" + m.Artifacts.GenRoot + "/" + dir; goPkg != want {
			out = append(out, fileFinding(m, f.Path, max(f.GoPackageLine, f.PackageLine, 1), fmt.Sprintf("%s has go_package %q", f.Path, f.GoPackage),
				Guidance{Design: layoutDesign, Principle: layoutPrinciple, Change: fmt.Sprintf("Set option go_package to the import path %s and, after the semicolon, the package name %s", want, strings.ReplaceAll(dir, "/", ""))}))
		}
	}
	for _, g := range m.Artifacts.Gen {
		if g.Generated {
			continue
		}
		out = append(out, fileFinding(m, g.Path, 1, g.Path+" has no generated-code header", Guidance{
			Design:    "Hand-written code sits among the generated contracts, so it sits outside every context",
			Principle: "the generated-code root holds the generated published language, and each context translates it in its own adapters",
			Change:    "Give the code a home in the transport or infrastructure adapter of the context that uses the contract, then rerun buf generate",
		}))
	}
	return out
}

func layoutChange(f project.ProtoFile) string {
	parts := strings.Split(f.Package, ".")
	if len(parts) == 3 && parts[1] == "internal" {
		return fmt.Sprintf("Publish it as the private contract proto/%s/private/%s with package %s.private.%s", parts[0], parts[2], parts[0], parts[2])
	}
	return "Publish the file in proto/<ctx>/<audience>/v<N> with package <ctx>.<audience>.v<N>"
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
			if !secretField(field.Name) || issuedToCaller(field.Message) {
				continue
			}
			out = append(out, fileFinding(m, f.Path, field.Line, fmt.Sprintf("public contract field %s.%s names a secret", field.Message, field.Name), Guidance{
				Design:    "The public contract hands a secret to every caller outside the service",
				Principle: "a public contract publishes what its outside audience may see, and private contracts serve trusted callers",
				Change:    fmt.Sprintf("Carry %s in a private contract, or publish a derived value such as a masked hint or an expiry", field.Name),
			}))
		}
	}
	return out
}

func issuedToCaller(message string) bool {
	top, _, _ := strings.Cut(message, ".")
	return strings.HasSuffix(top, "Response")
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

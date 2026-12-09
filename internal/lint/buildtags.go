package lint

import (
	"bufio"
	"fmt"
	"go/build/constraint"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/go-jimu/jimu/internal/project"
)

var knownTags = map[string]bool{
	"cgo": true, "gc": true, "gccgo": true, "ignore": true, "unix": true,
	"aix": true, "android": true, "darwin": true, "dragonfly": true, "freebsd": true, "hurd": true, "illumos": true,
	"ios": true, "js": true, "linux": true, "nacl": true, "netbsd": true, "openbsd": true, "plan9": true,
	"solaris": true, "wasip1": true, "windows": true, "zos": true,
	"386": true, "amd64": true, "arm": true, "arm64": true, "loong64": true, "mips": true, "mips64": true,
	"mips64le": true, "mipsle": true, "ppc64": true, "ppc64le": true, "riscv64": true, "s390x": true, "wasm": true,
}

func init() {
	for _, tag := range project.BuildTags {
		knownTags[tag] = true
	}
}

func unknownBuildTags(root string, units []*packages.Package) []string {
	seen := map[string]bool{}
	var warnings []string
	for _, pkg := range units {
		files := append(append([]string(nil), pkg.GoFiles...), pkg.IgnoredFiles...)
		for _, file := range files {
			if seen[file] || !strings.HasSuffix(file, ".go") {
				continue
			}
			seen[file] = true
			for _, tag := range unknownTagsIn(file) {
				rel, err := filepath.Rel(root, file)
				if err != nil {
					rel = file
				}
				warnings = append(warnings, fmt.Sprintf(
					"%s: build tag %q is outside the tags jimu loads. jimu checks files built for GOOS/GOARCH tags and %s; tag the file %s to have it checked",
					filepath.ToSlash(rel), tag, strings.Join(project.BuildTags, ", "), project.BuildTags[0]))
			}
		}
	}
	sort.Strings(warnings)
	return warnings
}

func unknownTagsIn(file string) []string {
	f, err := os.Open(file)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	var tags []string
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if strings.HasPrefix(line, "package ") {
			break
		}
		if !constraint.IsGoBuild(line) {
			continue
		}
		expr, err := constraint.Parse(line)
		if err != nil {
			continue
		}
		for _, tag := range tagsOf(expr) {
			if !knownTag(tag) {
				tags = append(tags, tag)
			}
		}
	}
	return tags
}

func tagsOf(expr constraint.Expr) []string {
	switch e := expr.(type) {
	case *constraint.TagExpr:
		return []string{e.Tag}
	case *constraint.NotExpr:
		return tagsOf(e.X)
	case *constraint.AndExpr:
		return append(tagsOf(e.X), tagsOf(e.Y)...)
	case *constraint.OrExpr:
		return append(tagsOf(e.X), tagsOf(e.Y)...)
	}
	return nil
}

func knownTag(tag string) bool {
	return knownTags[tag] || strings.HasPrefix(tag, "go1.") || strings.HasPrefix(tag, "goexperiment.")
}

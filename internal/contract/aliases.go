package contract

import (
	"go/token"
	"go/types"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

var versionName = regexp.MustCompile(`^v[0-9]+$`)

// aliases names each imported package once, unique among the file's imports and the reserved names.
type aliases struct {
	byPath      map[string]string
	taken       map[string]bool
	used        map[string]bool
	runtimePath string
}

func newAliases(reserved []string, runtime string) *aliases {
	a := &aliases{byPath: map[string]string{}, taken: map[string]bool{}, used: map[string]bool{}, runtimePath: runtime}
	for _, name := range reserved {
		a.taken[name] = true
	}
	a.assign("context", "context")
	a.assign(runtime, "connect")
	return a
}

func (a *aliases) assign(importPath, base string) string {
	if alias, ok := a.byPath[importPath]; ok {
		return alias
	}
	alias := base
	for i := 2; a.taken[alias] || token.IsKeyword(alias); i++ {
		alias = base + strconv.Itoa(i)
	}
	a.taken[alias] = true
	a.byPath[importPath] = alias
	return alias
}

func (a *aliases) alias(pkg *types.Package) string {
	base := pkg.Name()
	if versionName.MatchString(base) {
		base = identifier(path.Base(path.Dir(pkg.Path()))) + base
	}
	alias := a.assign(pkg.Path(), base)
	a.used[pkg.Path()] = true
	return alias
}

func (a *aliases) runtime() string {
	a.used[a.runtimePath] = true
	return a.byPath[a.runtimePath]
}

func (a *aliases) imports() []Import {
	var imports []Import
	for p := range a.used {
		imports = append(imports, Import{Alias: a.byPath[p], Path: p})
	}
	slices.SortFunc(imports, func(x, y Import) int { return strings.Compare(x.Path, y.Path) })
	return imports
}

func identifier(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

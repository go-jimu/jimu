package add

import (
	"fmt"
	"go/token"
	"go/types"
	"regexp"
	"strings"
	"unicode"

	"github.com/go-jimu/jimu/internal/usage"
)

var (
	namePattern      = regexp.MustCompile(`^[a-z][a-z0-9]*$`)
	aggregatePattern = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*$`)
)

// shadowed are the package names the context's files import; a variable named after the Aggregate must not hide them.
var shadowed = map[string]bool{
	"application": true, "connect": true, "connecthttp": true, "context": true, "database": true,
	"domain": true, "errors": true, "event": true, "http": true, "httptest": true, "infrastructure": true,
	"jimumysql": true, "jimupgx": true, "mysqltest": true, "oops": true, "pgx": true, "postgrestest": true,
	"query": true, "sql": true, "strings": true,
	"testing": true, "time": true, "transaction": true, "transactiontest": true, "uuid": true,
	"validate": true, "validator": true,
}

// names are the spellings of the context's name the templates use.
type names struct {
	Name      string
	Aggregate string
	Var       string
	Receiver  string
	Plural    string
	Snake     string
	Words     string
}

func newNames(name, aggregate string) (names, error) {
	if !namePattern.MatchString(name) {
		return names{}, usage.Wrap(fmt.Errorf("context name %q is not a lowercase word; pass one such as order, matching [a-z][a-z0-9]*, since it names the Go package, the proto package and the table", name))
	}
	if token.IsKeyword(name) || types.Universe.Lookup(name) != nil || name == "main" {
		return names{}, usage.Wrap(fmt.Errorf("context name %q is a Go keyword or predeclared name; pass another word, such as %sing or %ss", name, name, name))
	}
	if aggregate == "" {
		aggregate = strings.ToUpper(name[:1]) + name[1:]
	}
	if !aggregatePattern.MatchString(aggregate) {
		return names{}, usage.Wrap(fmt.Errorf("aggregate %q is not an exported Go identifier; pass --aggregate in UpperCamelCase, such as Order", aggregate))
	}
	n := names{Name: name, Aggregate: aggregate, Plural: plural(aggregate), Snake: snake(aggregate)}
	n.Words = strings.ReplaceAll(n.Snake, "_", " ")
	n.Var = strings.ToLower(aggregate[:1]) + aggregate[1:]
	if token.IsKeyword(n.Var) || types.Universe.Lookup(n.Var) != nil || shadowed[n.Var] {
		n.Var += "Aggregate"
	}
	n.Receiver = n.Var[:1]
	return n, nil
}

func plural(word string) string {
	switch {
	case strings.HasSuffix(word, "s"), strings.HasSuffix(word, "x"), strings.HasSuffix(word, "z"),
		strings.HasSuffix(word, "ch"), strings.HasSuffix(word, "sh"):
		return word + "es"
	case strings.HasSuffix(word, "y") && len(word) > 1 && !strings.ContainsRune("aeiou", rune(word[len(word)-2])):
		return word[:len(word)-1] + "ies"
	}
	return word + "s"
}

func snake(word string) string {
	runes := []rune(word)
	var b strings.Builder
	for i, r := range runes {
		if i > 0 && unicode.IsUpper(r) {
			prev := runes[i-1]
			nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && nextLower) {
				b.WriteByte('_')
			}
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

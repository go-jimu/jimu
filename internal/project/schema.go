package project

import (
	pathpkg "path"
	"regexp"
	"strings"
)

// Schema is the lexical reading of one migrations/<db>/schema.sql.
type Schema struct {
	Database   string
	Path       string
	Tables     []Table
	Statements []Statement
	Err        error
}

// Statement is one CREATE statement of a schema or a patch, by the kind of object it creates.
type Statement struct {
	Kind string
	Line int
}

// Table is a CREATE TABLE statement with the annotations of the comment block above it.
type Table struct {
	Name        string
	Line        int
	Owner       string
	OwnerLine   int
	Role        string
	Comment     bool
	Engine      string
	Collation   string
	Columns     []Column
	Indexes     []Index
	ForeignKeys []int
}

// Column is a column definition of a table.
type Column struct {
	Name    string
	Type    string
	Line    int
	Comment bool
}

// IndexKind is the kind of an index definition.
type IndexKind string

// Index kinds.
const (
	IndexPrimary IndexKind = "primary"
	IndexUnique  IndexKind = "unique"
	IndexKey     IndexKind = "key"
)

// Index is an index definition of a table; Columns holds the named columns, leaving out expressions.
type Index struct {
	Name    string
	Kind    IndexKind
	Columns []string
	Line    int
}

// Column returns the table's column with the given name.
func (t Table) Column(name string) (Column, bool) {
	for _, c := range t.Columns {
		if c.Name == name {
			return c, true
		}
	}
	return Column{}, false
}

var (
	ownerAnnotation = regexp.MustCompile(`^--\s*Owner:\s*(\S*)`)
	roleAnnotation  = regexp.MustCompile(`^--\s*Role:\s*(\S*)`)
	createdObjects  = map[string]bool{"TABLE": true, "VIEW": true, "TRIGGER": true, "PROCEDURE": true, "FUNCTION": true, "EVENT": true, "INDEX": true, "TYPE": true}
)

// ParseSchema reads the tables and CREATE statements of the schema file at path, skipping clauses it does not model and quoting as the database its directory names does.
func ParseSchema(path string, src []byte) Schema {
	s := Schema{Path: path}
	tokens, err := lexSQL(string(src), DialectOf(pathpkg.Base(pathpkg.Dir(path))))
	s.Err = err
	for _, st := range splitStatements(tokens) {
		kind, at := createKind(st.tokens)
		if kind == "" {
			continue
		}
		s.Statements = append(s.Statements, Statement{Kind: kind, Line: st.tokens[0].line})
		if kind == "TABLE" {
			s.Tables = append(s.Tables, parseTable(st, at))
		}
	}
	return s
}

func createKind(tokens []sqlToken) (string, int) {
	if len(tokens) == 0 || !tokens[0].is("CREATE") {
		return "", 0
	}
	for i := 1; i < len(tokens) && i < 12; i++ {
		if w := strings.ToUpper(tokens[i].text); tokens[i].kind == sqlWord && createdObjects[w] {
			return w, i
		}
	}
	return "", 0
}

func parseTable(st sqlStatement, at int) Table {
	tokens := st.tokens
	t := Table{Line: tokens[0].line}
	for _, c := range st.comments {
		if m := ownerAnnotation.FindStringSubmatch(c.text); m != nil {
			t.Owner, t.OwnerLine = m[1], c.line
		}
		if m := roleAnnotation.FindStringSubmatch(c.text); m != nil {
			t.Role = m[1]
		}
	}
	i := at + 1
	if i+2 < len(tokens) && tokens[i].is("IF") && tokens[i+1].is("NOT") && tokens[i+2].is("EXISTS") {
		i += 3
	}
	for i < len(tokens) && tokens[i].name() {
		t.Name = tokens[i].text
		i++
		if i >= len(tokens) || !tokens[i].punct(".") {
			break
		}
		i++
	}
	if i >= len(tokens) || !tokens[i].punct("(") {
		return t
	}
	end := matchingParen(tokens, i)
	for _, def := range splitTopLevel(tokens[i+1 : end]) {
		t.addDefinition(def)
	}
	if end < len(tokens) {
		t.readOptions(tokens[end+1:])
	}
	return t
}

func (t *Table) addDefinition(def []sqlToken) {
	if len(def) == 0 {
		return
	}
	first := def[0]
	if first.is("CONSTRAINT") {
		def = def[1:]
		if len(def) > 0 && def[0].name() && !isConstraintKeyword(def[0]) {
			def = def[1:]
		}
		if len(def) == 0 {
			return
		}
		first = def[0]
	}
	switch {
	case first.is("PRIMARY"):
		t.Indexes = append(t.Indexes, parseIndex(IndexPrimary, def[1:], first.line))
	case first.is("UNIQUE"):
		t.Indexes = append(t.Indexes, parseIndex(IndexUnique, def[1:], first.line))
	case first.is("KEY"), first.is("INDEX"), first.is("FULLTEXT"), first.is("SPATIAL"):
		t.Indexes = append(t.Indexes, parseIndex(IndexKey, def, first.line))
	case first.is("FOREIGN"):
		t.ForeignKeys = append(t.ForeignKeys, first.line)
	case first.is("CHECK"), first.is("PERIOD"):
	case first.name() && len(def) > 1:
		t.addColumn(def)
	}
}

func isConstraintKeyword(tok sqlToken) bool {
	return tok.is("PRIMARY") || tok.is("UNIQUE") || tok.is("FOREIGN") || tok.is("CHECK")
}

func (t *Table) addColumn(def []sqlToken) {
	c := Column{Name: def[0].text, Type: columnType(def[1:]), Line: def[0].line}
	depth := 0
	for i, tok := range def {
		switch {
		case tok.punct("("):
			depth++
		case tok.punct(")"):
			depth--
		case depth == 0 && tok.is("PRIMARY") && i+1 < len(def) && def[i+1].is("KEY"):
			t.Indexes = append(t.Indexes, Index{Kind: IndexPrimary, Columns: []string{c.Name}, Line: tok.line})
		case depth == 0 && tok.is("COMMENT") && i+1 < len(def) && def[i+1].kind == sqlString:
			c.Comment = true
		case depth == 0 && tok.is("REFERENCES"):
			t.ForeignKeys = append(t.ForeignKeys, tok.line)
		}
	}
	t.Columns = append(t.Columns, c)
}

var typeSynonyms = map[string]string{
	"double precision":            "double",
	"character varying":           "varchar",
	"character":                   "char",
	"bpchar":                      "char",
	"float4":                      "real",
	"float8":                      "double",
	"timestamp with time zone":    "timestamptz",
	"timestamp without time zone": "timestamp",
	"time with time zone":         "timetz",
	"time without time zone":      "time",
}

// columnType returns the type a column definition starts with, lower-cased, a type of several words such as TIMESTAMP WITH TIME ZONE under its one-word name.
func columnType(def []sqlToken) string {
	words := []string{strings.ToLower(def[0].text)}
	rest := def[1:]
	if len(rest) > 0 && rest[0].punct("(") {
		rest = rest[min(matchingParen(rest, 0)+1, len(rest)):]
	}
	switch {
	case len(rest) > 0 && (rest[0].is("PRECISION") || rest[0].is("VARYING")):
		words = append(words, strings.ToLower(rest[0].text))
	case len(rest) > 2 && (rest[0].is("WITH") || rest[0].is("WITHOUT")) && rest[1].is("TIME") && rest[2].is("ZONE"):
		words = append(words, strings.ToLower(rest[0].text), "time", "zone")
	}
	name := strings.Join(words, " ")
	if synonym, ok := typeSynonyms[name]; ok {
		return synonym
	}
	return words[0]
}

func parseIndex(kind IndexKind, def []sqlToken, line int) Index {
	idx := Index{Kind: kind, Line: line}
	i := 0
	for i < len(def) && (def[i].is("KEY") || def[i].is("INDEX") || def[i].is("FULLTEXT") || def[i].is("SPATIAL")) {
		i++
	}
	if i < len(def) && def[i].name() && !def[i].is("USING") {
		idx.Name = def[i].text
		i++
	}
	for i < len(def) && !def[i].punct("(") {
		i++
	}
	if i >= len(def) {
		return idx
	}
	end := matchingParen(def, i)
	for _, part := range splitTopLevel(def[i+1 : end]) {
		if len(part) > 0 && part[0].name() {
			idx.Columns = append(idx.Columns, part[0].text)
		}
	}
	return idx
}

func (t *Table) readOptions(tokens []sqlToken) {
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		if tok.is("PARTITION") {
			return
		}
		value := func() string {
			j := i + 1
			if j < len(tokens) && tokens[j].punct("=") {
				j++
			}
			if j < len(tokens) {
				return tokens[j].text
			}
			return ""
		}
		switch {
		case tok.is("ENGINE"):
			t.Engine = strings.ToLower(value())
		case tok.is("COLLATE"):
			t.Collation = strings.ToLower(value())
		case tok.is("COMMENT"):
			t.Comment = true
		}
	}
}

// Segment is one appended change of a patch file: the statements after an Intent header.
type Segment struct {
	Line          int
	Intent        bool
	Compatibility bool
	Reversal      bool
	Statements    int
}

// Patch is the lexical reading of one migrations/<db>/patches/*.sql file.
type Patch struct {
	Database   string
	Path       string
	Segments   []Segment
	Statements []Statement
	Err        error
}

var patchHeader = regexp.MustCompile(`^--\s*(Intent|Compatibility|Reversal):`)

// ParsePatch splits the patch file at path into segments, each starting at an Intent header, quoting as the database its migrations directory names does.
func ParsePatch(path string, src []byte) Patch {
	p := Patch{Path: path}
	tokens, err := lexSQL(string(src), DialectOf(pathpkg.Base(pathpkg.Dir(pathpkg.Dir(path)))))
	p.Err = err
	for _, st := range splitStatements(tokens) {
		if kind, _ := createKind(st.tokens); kind != "" {
			p.Statements = append(p.Statements, Statement{Kind: kind, Line: st.tokens[0].line})
		}
	}
	var cur *Segment
	statement := false
	for _, tok := range tokens {
		header := ""
		if tok.kind == sqlComment {
			if m := patchHeader.FindStringSubmatch(tok.text); m != nil {
				header = m[1]
			}
		}
		switch {
		case header == "Intent":
			p.Segments = append(p.Segments, Segment{Line: tok.line, Intent: true})
			cur, statement = &p.Segments[len(p.Segments)-1], false
		case header != "" && cur != nil:
			cur.Compatibility = cur.Compatibility || header == "Compatibility"
			cur.Reversal = cur.Reversal || header == "Reversal"
		case tok.kind == sqlComment:
		case tok.punct(";"):
			statement = false
		default:
			if cur == nil {
				p.Segments = append(p.Segments, Segment{Line: tok.line})
				cur = &p.Segments[len(p.Segments)-1]
			}
			if !statement {
				cur.Statements++
				statement = true
			}
		}
	}
	return p
}

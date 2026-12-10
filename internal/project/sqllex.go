package project

import (
	"fmt"
	"regexp"
	"strings"
)

type sqlKind int

const (
	sqlWord sqlKind = iota
	sqlIdent
	sqlString
	sqlPunct
	sqlComment
)

type sqlToken struct {
	kind sqlKind
	text string
	line int
}

func (t sqlToken) is(word string) bool {
	return t.kind == sqlWord && strings.EqualFold(t.text, word)
}

func (t sqlToken) punct(p string) bool {
	return t.kind == sqlPunct && t.text == p
}

func (t sqlToken) name() bool {
	return t.kind == sqlWord || t.kind == sqlIdent
}

type sqlLexer struct {
	src      string
	pos      int
	line     int
	out      []sqlToken
	standard bool
}

// lexSQL splits src into tokens as dialect quotes: PostgreSQL reads "x" as an identifier, a backslash as itself, # as an operator and $tag$...$tag$ as text; every other dialect reads as MySQL does.
func lexSQL(src string, dialect Database) ([]sqlToken, error) {
	l := &sqlLexer{src: src, line: 1, standard: dialect == PostgreSQL}
	for l.pos < len(l.src) {
		if err := l.next(); err != nil {
			return l.out, err
		}
	}
	return l.out, nil
}

func (l *sqlLexer) next() error {
	c := l.src[l.pos]
	rest := l.src[l.pos:]
	switch {
	case c == '\n':
		l.line++
		l.pos++
	case c == ' ' || c == '\t' || c == '\r':
		l.pos++
	case strings.HasPrefix(rest, "--") && (l.standard || len(rest) == 2 || rest[2] == ' ' || rest[2] == '\t' || rest[2] == '\n' || rest[2] == '\r'), c == '#' && !l.standard:
		l.lineComment()
	case strings.HasPrefix(rest, "/*"):
		return l.blockComment()
	case c == '"' && l.standard:
		return l.quoted(sqlIdent, c, false)
	case c == '$' && l.standard && dollarTag.MatchString(rest):
		return l.dollarQuoted(dollarTag.FindString(rest))
	case c == '\'' || c == '"':
		return l.quoted(sqlString, c, !l.standard)
	case c == '`':
		return l.quoted(sqlIdent, c, false)
	case isWordByte(c):
		start := l.pos
		for l.pos < len(l.src) && isWordByte(l.src[l.pos]) {
			l.pos++
		}
		l.emit(sqlWord, l.src[start:l.pos], l.line)
	default:
		l.emit(sqlPunct, string(c), l.line)
		l.pos++
	}
	return nil
}

var dollarTag = regexp.MustCompile(`^\$([A-Za-z_][A-Za-z0-9_]*)?\$`)

func (l *sqlLexer) dollarQuoted(tag string) error {
	line := l.line
	body := l.src[l.pos+len(tag):]
	end := strings.Index(body, tag)
	if end < 0 {
		return fmt.Errorf("line %d: unterminated %s text", line, tag)
	}
	l.line += strings.Count(body[:end], "\n")
	l.pos += 2*len(tag) + end
	l.emit(sqlString, body[:end], line)
	return nil
}

func (l *sqlLexer) emit(kind sqlKind, text string, line int) {
	l.out = append(l.out, sqlToken{kind: kind, text: text, line: line})
}

func (l *sqlLexer) lineComment() {
	end := strings.IndexByte(l.src[l.pos:], '\n')
	if end < 0 {
		end = len(l.src) - l.pos
	}
	l.emit(sqlComment, strings.TrimRight(l.src[l.pos:l.pos+end], "\r"), l.line)
	l.pos += end
}

func (l *sqlLexer) blockComment() error {
	start, line := l.pos, l.line
	end := strings.Index(l.src[l.pos+2:], "*/")
	if end < 0 {
		return fmt.Errorf("line %d: unterminated /* comment", line)
	}
	l.pos += end + 4
	text := l.src[start:l.pos]
	l.line += strings.Count(text, "\n")
	l.emit(sqlComment, text, line)
	return nil
}

func (l *sqlLexer) quoted(kind sqlKind, q byte, backslash bool) error {
	line := l.line
	var b strings.Builder
	l.pos++
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		switch {
		case backslash && c == '\\' && l.pos+1 < len(l.src):
			b.WriteByte(l.src[l.pos+1])
			l.pos += 2
			continue
		case c == q && l.pos+1 < len(l.src) && l.src[l.pos+1] == q:
			b.WriteByte(q)
			l.pos += 2
			continue
		case c == q:
			l.pos++
			l.emit(kind, b.String(), line)
			return nil
		case c == '\n':
			l.line++
		}
		b.WriteByte(c)
		l.pos++
	}
	return fmt.Errorf("line %d: unterminated %c quote", line, q)
}

func isWordByte(c byte) bool {
	return c == '_' || c == '$' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

type sqlStatement struct {
	comments []sqlToken
	tokens   []sqlToken
}

func splitStatements(tokens []sqlToken) []sqlStatement {
	var (
		out []sqlStatement
		cur sqlStatement
	)
	for _, t := range tokens {
		switch {
		case t.kind == sqlComment && len(cur.tokens) == 0:
			cur.comments = append(cur.comments, t)
		case t.kind == sqlComment:
		case t.punct(";"):
			if len(cur.tokens) > 0 {
				out = append(out, cur)
			}
			cur = sqlStatement{}
		default:
			cur.tokens = append(cur.tokens, t)
		}
	}
	if len(cur.tokens) > 0 {
		out = append(out, cur)
	}
	return out
}

func matchingParen(tokens []sqlToken, open int) int {
	depth := 0
	for i := open; i < len(tokens); i++ {
		switch {
		case tokens[i].punct("("):
			depth++
		case tokens[i].punct(")"):
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return len(tokens)
}

func splitTopLevel(tokens []sqlToken) [][]sqlToken {
	var (
		out   [][]sqlToken
		start int
		depth int
	)
	for i, t := range tokens {
		switch {
		case t.punct("("):
			depth++
		case t.punct(")"):
			depth--
		case t.punct(",") && depth == 0:
			out = append(out, tokens[start:i])
			start = i + 1
		}
	}
	return append(out, tokens[start:])
}

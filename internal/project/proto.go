package project

import (
	"fmt"
	"strings"
)

// ProtoFile is the lexical reading of one local .proto file.
type ProtoFile struct {
	Path          string
	Package       string
	PackageLine   int
	GoPackage     string
	GoPackageLine int
	Fields        []ProtoField
	Err           error
}

// ProtoField is a field of a message; Message is the dotted path of nested message names.
type ProtoField struct {
	Message string
	Name    string
	Line    int
}

type protoToken struct {
	text   string
	line   int
	quoted bool
}

// ParseProto reads the package, go_package option and message fields of a .proto file.
func ParseProto(path string, src []byte) ProtoFile {
	f := ProtoFile{Path: path}
	tokens, err := lexProto(string(src))
	f.Err = err
	var (
		blocks    []string
		statement []protoToken
	)
	for _, tok := range tokens {
		switch {
		case !tok.quoted && tok.text == "{":
			blocks = append(blocks, blockName(statement, blocks))
			statement = nil
		case !tok.quoted && tok.text == "}":
			if len(blocks) > 0 {
				blocks = blocks[:len(blocks)-1]
			}
			statement = nil
		case !tok.quoted && tok.text == ";":
			f.addStatement(statement, blocks)
			statement = nil
		default:
			statement = append(statement, tok)
		}
	}
	return f
}

func blockName(statement []protoToken, blocks []string) string {
	if len(statement) >= 2 && statement[0].text == "message" {
		if parent := enclosingMessage(blocks); parent != "" {
			return "message " + parent + "." + statement[1].text
		}
		return "message " + statement[1].text
	}
	if len(statement) >= 1 && statement[0].text == "oneof" {
		return "oneof " + enclosingMessage(blocks)
	}
	if len(statement) >= 1 {
		return statement[0].text
	}
	return ""
}

func enclosingMessage(blocks []string) string {
	if len(blocks) == 0 {
		return ""
	}
	last := blocks[len(blocks)-1]
	if name, ok := strings.CutPrefix(last, "message "); ok {
		return name
	}
	if name, ok := strings.CutPrefix(last, "oneof "); ok {
		return name
	}
	return ""
}

func (f *ProtoFile) addStatement(st []protoToken, blocks []string) {
	if len(st) == 0 {
		return
	}
	if len(blocks) == 0 {
		switch {
		case st[0].text == "package" && len(st) >= 2:
			f.Package, f.PackageLine = joinTokens(st[1:]), st[0].line
		case st[0].text == "option" && len(st) >= 4 && st[1].text == "go_package" && st[2].text == "=" && st[3].quoted:
			f.GoPackage, f.GoPackageLine = st[3].text, st[0].line
		}
		return
	}
	message := enclosingMessage(blocks)
	if message == "" {
		return
	}
	switch st[0].text {
	case "option", "reserved", "extensions", "extend":
		return
	}
	for i, tok := range st {
		if !tok.quoted && tok.text == "=" && i > 0 {
			f.Fields = append(f.Fields, ProtoField{Message: message, Name: st[i-1].text, Line: st[i-1].line})
			return
		}
	}
}

func joinTokens(tokens []protoToken) string {
	var b strings.Builder
	for _, t := range tokens {
		b.WriteString(t.text)
	}
	return b.String()
}

func lexProto(src string) ([]protoToken, error) {
	var (
		out  []protoToken
		line = 1
	)
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == '\n':
			line++
			i++
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case strings.HasPrefix(src[i:], "//"):
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case strings.HasPrefix(src[i:], "/*"):
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				return out, fmt.Errorf("line %d: unterminated /* comment", line)
			}
			line += strings.Count(src[i:i+end+4], "\n")
			i += end + 4
		case c == '"' || c == '\'':
			j := i + 1
			for j < len(src) && src[j] != c && src[j] != '\n' {
				if src[j] == '\\' {
					j++
				}
				j++
			}
			if j >= len(src) || src[j] != c {
				return out, fmt.Errorf("line %d: unterminated string", line)
			}
			out = append(out, protoToken{text: src[i+1 : j], line: line, quoted: true})
			i = j + 1
		case isProtoWord(c):
			j := i
			for j < len(src) && isProtoWord(src[j]) {
				j++
			}
			out = append(out, protoToken{text: src[i:j], line: line})
			i = j
		default:
			out = append(out, protoToken{text: string(c), line: line})
			i++
		}
	}
	return out, nil
}

func isProtoWord(c byte) bool {
	return c == '_' || c == '.' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

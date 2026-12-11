package project

import "strings"

// valueSymbols lists, for each package that holds values beside code that does IO, the package-level names that are values; a method counts with its receiver type.
var valueSymbols = map[string]map[string]bool{
	"net/http": names(
		"Header", "Cookie", "SameSite", "Request", "Response",
		"SameSiteDefaultMode", "SameSiteLaxMode", "SameSiteStrictMode", "SameSiteNoneMode",
		"NewRequest", "NewRequestWithContext", "StatusText", "CanonicalHeaderKey",
		"ParseCookie", "ParseSetCookie", "ParseTime", "TimeFormat", "ErrNoCookie",
	),
	"log/slog": names(
		"Value", "Attr", "LogValuer", "Kind",
		"KindAny", "KindBool", "KindDuration", "KindFloat64", "KindInt64", "KindString", "KindTime", "KindUint64", "KindGroup", "KindLogValuer",
		"AnyValue", "BoolValue", "DurationValue", "Float64Value", "GroupValue", "IntValue", "Int64Value", "StringValue", "TimeValue", "Uint64Value",
		"Any", "Bool", "Duration", "Float64", "Group", "Int", "Int64", "String", "Time", "Uint64",
	),
}

var valuePrefixes = map[string][]string{
	"net/http": {"Status", "Method"},
}

func names(list ...string) map[string]bool {
	out := make(map[string]bool, len(list))
	for _, n := range list {
		out[n] = true
	}
	return out
}

// HoldsValues reports whether the package at path holds values beside code that does IO, so that a rule reads which of its symbols a file uses.
func HoldsValues(path string) bool {
	return valueSymbols[path] != nil
}

// IsValue reports whether s, a symbol of a package that HoldsValues, is a value: a value type, its method, a constant or a constructor of one.
func IsValue(s Symbol) bool {
	set := valueSymbols[s.Path]
	if set == nil {
		return false
	}
	name, _, _ := strings.Cut(s.Name, ".")
	if set[name] {
		return true
	}
	for _, prefix := range valuePrefixes[s.Path] {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

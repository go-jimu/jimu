package rules

import (
	"go/ast"
	"go/constant"
	"go/types"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

const slogPath = "log/slog"

var snakeKey = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)

var errorType = types.Universe.Lookup("error").Type().Underlying().(*types.Interface)

var useCtxAndLoggingError = Rule{
	ID:        "log/use-ctx-and-logging-error",
	Kind:      KindStyle,
	Checks:    "services log through `log/slog`; with a ctx in scope they use the `*Context` or `LogAttrs` forms; errors go through `logging.Error(err)`; keys are snake_case",
	Severity:  SeverityError,
	Mechanism: MechSymbol,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer: symbolPolicy("log/use-ctx-and-logging-error", "Logs are structured, carry the context and record errors one way.", []symbolRow{
		{
			match: stdSymbols("log", "Print", "Printf", "Println", "Fatal", "Fatalf", "Fatalln", "Panic", "Panicf", "Panicln"),
			where: func(s Source) bool { return s.Role.Area != project.AreaCmd || !within(s.Role.Sub, "client") },
			Guidance: Guidance{
				Design: "Services log through log/slog, so every record is structured and carries the context's attributes",
				Change: "Call logging.FromContext(ctx).InfoContext(ctx, msg, attrs...) or the injected *slog.Logger",
			},
		},
		{
			match: stdSymbols(slogPath, "Debug", "Info", "Warn", "Error", "Logger.Debug", "Logger.Info", "Logger.Warn", "Logger.Error"),
			where: anywhere,
			check: slogCall(1, true),
		},
		{
			match: stdSymbols(slogPath, "DebugContext", "InfoContext", "WarnContext", "ErrorContext",
				"Logger.DebugContext", "Logger.InfoContext", "Logger.WarnContext", "Logger.ErrorContext"),
			where: anywhere,
			check: slogCall(2, false),
		},
		{
			match: stdSymbols(slogPath, "Log", "Logger.Log"),
			where: anywhere,
			check: slogCall(3, false),
		},
		{
			match: stdSymbols(slogPath, "With", "Logger.With"),
			where: anywhere,
			check: slogCall(0, false),
		},
		{
			match: stdSymbols(slogPath, "String", "Int", "Int64", "Uint64", "Float64", "Bool", "Time", "Duration", "Any", "Group"),
			where: anywhere,
			check: slogAttr,
		},
	}),
}

func slogCall(first int, needsCtx bool) func(*analysis.Pass, Source, symbolUse) []symbolFinding {
	return func(pass *analysis.Pass, s Source, u symbolUse) []symbolFinding {
		if u.Call == nil {
			return nil
		}
		var out []symbolFinding
		if ctx := ctxInScope(pass, u.Stack); needsCtx && ctx != "" {
			method := u.Object.Name() + "Context"
			out = append(out, symbolFinding{
				Pos:   u.Expr.Pos(),
				Found: s.Rel + " calls " + u.Name + " with " + ctx + " in scope",
				Guidance: Guidance{
					Design: "Log calls pass the request context, so trace and request attributes reach the record",
					Change: "Call " + method + "(" + ctx + ", msg, attrs...)",
				},
			})
		}
		if len(u.Call.Args) <= first || u.Call.Ellipsis.IsValid() {
			return out
		}
		return append(out, argFindings(pass, s, u.Call.Args[first:])...)
	}
}

func argFindings(pass *analysis.Pass, s Source, args []ast.Expr) []symbolFinding {
	var out []symbolFinding
	for i := 0; i < len(args); i++ {
		t := pass.TypesInfo.TypeOf(args[i])
		if t == nil || isNamed(t, slogPath, "Attr") {
			continue
		}
		if key, ok := constString(pass, args[i]); ok {
			if f, bad := keyFinding(s, args[i], key); bad {
				out = append(out, f)
			}
			if i+1 < len(args) && isError(pass.TypesInfo.TypeOf(args[i+1])) {
				out = append(out, errorFinding(s, args[i+1]))
			}
			i++
			continue
		}
		if isError(t) {
			out = append(out, errorFinding(s, args[i]))
		}
	}
	return out
}

func slogAttr(pass *analysis.Pass, s Source, u symbolUse) []symbolFinding {
	if u.Call == nil || len(u.Call.Args) == 0 {
		return nil
	}
	var out []symbolFinding
	if key, ok := constString(pass, u.Call.Args[0]); ok {
		if f, bad := keyFinding(s, u.Call.Args[0], key); bad {
			out = append(out, f)
		}
	}
	if u.Object.Name() == "Any" && len(u.Call.Args) == 2 && isError(pass.TypesInfo.TypeOf(u.Call.Args[1])) {
		out = append(out, errorFinding(s, u.Call))
	}
	return out
}

func keyFinding(s Source, at ast.Expr, key string) (symbolFinding, bool) {
	if snakeKey.MatchString(key) {
		return symbolFinding{}, false
	}
	return symbolFinding{
		Pos:   at.Pos(),
		Found: s.Rel + " logs the key " + `"` + key + `"`,
		Guidance: Guidance{
			Design: "Log attribute keys are snake_case, the form dashboards and alerts query",
			Change: `Rename the key to "` + toSnake(key) + `"`,
		},
	}, true
}

func errorFinding(s Source, at ast.Expr) symbolFinding {
	return symbolFinding{
		Pos:   at.Pos(),
		Found: s.Rel + " logs an error as a plain attribute",
		Guidance: Guidance{
			Design: "Errors are logged through logging.Error(err), which records the message and the oops context in one attribute",
			Change: "Pass logging.Error(err), or sloghelper.Error(err) below components v1, in place of the key and error",
		},
	}
}

func ctxInScope(pass *analysis.Pass, stack []ast.Node) string {
	for i := len(stack) - 1; i >= 0; i-- {
		var ft *ast.FuncType
		switch fn := stack[i].(type) {
		case *ast.FuncLit:
			ft = fn.Type
		case *ast.FuncDecl:
			ft = fn.Type
		default:
			continue
		}
		for _, field := range ft.Params.List {
			if !isNamed(pass.TypesInfo.TypeOf(field.Type), "context", "Context") {
				continue
			}
			for _, name := range field.Names {
				if name.Name != "_" {
					return name.Name
				}
			}
		}
	}
	return ""
}

func constString(pass *analysis.Pass, e ast.Expr) (string, bool) {
	tv, ok := pass.TypesInfo.Types[e]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(tv.Value), true
}

func isError(t types.Type) bool {
	if t == nil || isNamed(t, slogPath, "Attr") {
		return false
	}
	if b, ok := t.(*types.Basic); ok && b.Kind() == types.UntypedNil {
		return false
	}
	return types.Implements(t, errorType)
}

func toSnake(key string) string {
	var b strings.Builder
	prevLower := false
	for _, r := range key {
		switch {
		case unicode.IsUpper(r):
			if prevLower {
				b.WriteByte('_')
			}
			b.WriteRune(unicode.ToLower(r))
			prevLower = false
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			prevLower = true
		default:
			b.WriteByte('_')
			prevLower = false
		}
	}
	return b.String()
}

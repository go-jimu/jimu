package rules

import (
	"go/ast"
	"go/types"
	"regexp"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/go-jimu/jimu/internal/project"
)

var handlerNames = registryRow{
	what:  "outbox handler name",
	sites: []valueSite{callSite("outbox.Bind", 1), callSite("outbox.NewHandler", 0), callSite("publish.Bind", 1)},
	constant: Guidance{
		Design: "The outbox keys every pending delivery by handler name, so a name computed at runtime can change between deployments and strand the deliveries stored under the old one",
		Change: "Declare the name as a const and pass it",
	},
	unique: Guidance{
		Design: "Two handlers with one name share delivery records, so each marks the other's deliveries done",
		Change: "Rename one handler, and let its old deliveries drain before the rename ships",
	},
}

var handlerNameUnique = Rule{
	ID:        "outbox/handler-name-unique",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: project.ComponentsModule + "/event/outbox", Symbol: "Bind"},
	Checks:    "`outbox.Bind`, `outbox.NewHandler` and `publish.Bind` handler names are constants or zero-argument calls to a function whose body returns one, unique in the repository",
	Severity:  SeverityError,
	Mechanism: MechRegistry,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapOutbox},
	Scope:     ScopeGlobal,
	Analyzer:  registeredValues("outbox/handler-name-unique", "Outbox handler names are constant and unique.", handlerNames),
	Global:    registryGlobal(handlerNames),
}

var idempotencyScopes = registryRow{
	what:  "idempotency scope",
	sites: []valueSite{fieldSite("idempotency.Request", "Scope")},
	constant: Guidance{
		Design: "The guard keys every record by scope and key, so a scope computed at runtime can change between deployments and a retry misses the record its first attempt stored",
		Change: "Declare the scope as a const next to the use case and set Scope to it",
	},
	unique: Guidance{
		Design: "Two operations sharing a scope share request keys, so one replays the other's result",
		Change: "Give each operation its own scope, such as <ctx>.<operation>",
	},
}

var scopeUnique = Rule{
	ID:        "idempotency/scope-unique",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: project.ComponentsModule + "/idempotency", Symbol: "Request"},
	Checks:    "`idempotency.Request.Scope` is a constant or a zero-argument call to a function whose body returns one, unique in the repository",
	Severity:  SeverityError,
	Mechanism: MechRegistry,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapIdempotency},
	Scope:     ScopeGlobal,
	Analyzer:  registeredValues("idempotency/scope-unique", "Idempotency scopes are constant and unique.", idempotencyScopes),
	Global:    registryGlobal(idempotencyScopes),
}

var inboxConsumers = registryRow{
	what:  "inbox consumer name",
	sites: []valueSite{callSite("inbox.Inbox.Within", 1), callSite("inbox.Inbox.JoinTx", 1), callSite("inbox.Inbox.Middleware", 0)},
	constant: Guidance{
		Design: "The inbox records processed messages per consumer name, so a name computed at runtime can change between deployments and redelivered messages run again",
		Change: "Declare the consumer name as a const and pass it",
	},
	unique: Guidance{
		Design: "Two consumers sharing a name share deduplication records, so one skips messages only the other processed",
		Change: "Rename one consumer, such as <ctx>.<handler>",
	},
}

var consumerUnique = Rule{
	ID:        "inbox/consumer-unique",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: project.ComponentsModule + "/message/inbox", Symbol: "Inbox"},
	Checks:    "`inbox.Within`/`JoinTx`/`Middleware` consumer names are constants or zero-argument calls to a function whose body returns one, unique in the repository",
	Severity:  SeverityError,
	Mechanism: MechRegistry,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapInbox},
	Scope:     ScopeGlobal,
	Analyzer:  registeredValues("inbox/consumer-unique", "Inbox consumer names are constant and unique.", inboxConsumers),
	Global:    registryGlobal(inboxConsumers),
}

var taskKinds = registryRow{
	what:   "task kind",
	sites:  []valueSite{fieldSite("task.Definition", "Kind")},
	format: taskKindFormat,
	constant: Guidance{
		Design: "Queues route and decode every task by kind, so a kind computed at runtime can change between deployments and leave queued tasks unhandled",
		Change: "Write the kind as a string constant in the task.Definition",
	},
	unique: Guidance{
		Design: "Two definitions with one kind send both payloads to one handler, which then decodes the wrong payload",
		Change: "Rename one kind, keeping the <ctx>.<name>.v<N> form",
	},
	local: func(pass *analysis.Pass, m *project.Model) {
		runSymbolPolicy(pass, m, []symbolRow{{match: known("task.NewPeriodic"), where: anywhere, check: periodicFindings}})
	},
}

var kindUniqueAndPeriodic = Rule{
	ID:        "task/kind-unique-and-periodic",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: project.ComponentsModule + "/task", Symbol: "Definition"},
	Checks:    "`task.Definition.Kind` is unique and reads `<ctx>.<segments>.v<N>`, starting with the owning context and ending with the payload version; `NewPeriodic` gets a task with a fresh ID per run and its schedule alone, free of `WithProcessAt`, `WithDeadline` and `WithID`",
	Severity:  SeverityError,
	Mechanism: MechRegistry,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapTasks},
	Scope:     ScopeGlobal,
	Analyzer:  registeredValues("task/kind-unique-and-periodic", "Task kinds are unique and versioned; periodic tasks follow their schedule.", taskKinds),
	Global:    registryGlobal(taskKinds),
}

var (
	taskSegment  = `[a-z][a-z0-9]*([-_][a-z0-9]+)*`
	taskVersion  = regexp.MustCompile(`\.v[1-9][0-9]*$`)
	taskNonIdent = regexp.MustCompile(`[^a-z0-9_.-]+`)
)

func taskKindFormat(ctx, value string) (Guidance, bool) {
	prefix, owner := `[a-z][a-z0-9_]*`, "<ctx>"
	if ctx != "" {
		prefix, owner = regexp.QuoteMeta(ctx), ctx
	}
	if regexp.MustCompile(`^` + prefix + `(\.` + taskSegment + `)+\.v[1-9][0-9]*$`).MatchString(value) {
		return Guidance{}, false
	}
	return Guidance{
		Design: "The task queue routes and retries by kind, so a kind outside <ctx>.<segments>.v<N> hides which context owns the job and which payload version a worker decodes",
		Change: `Rename the kind to "` + suggestTaskKind(owner, value) + `"`,
	}, true
}

func suggestTaskKind(owner, value string) string {
	version := ".v1"
	if v := taskVersion.FindString(value); v != "" {
		version = v
	}
	body := taskNonIdent.ReplaceAllString(strings.ToLower(taskVersion.ReplaceAllString(value, "")), "_")
	segments := strings.FieldsFunc(body, func(r rune) bool { return r == '.' })
	if len(segments) > 1 || len(segments) == 1 && segments[0] == owner {
		segments = segments[1:]
	}
	if len(segments) == 0 {
		segments = []string{"<name>"}
	}
	return owner + "." + strings.Join(segments, ".") + version
}

func periodicFindings(pass *analysis.Pass, s Source, u symbolUse) []symbolFinding {
	if u.Call == nil || len(u.Call.Args) < 3 {
		return nil
	}
	var out []symbolFinding
	if builtWithID(pass, u.Call.Args[2], u.Stack) {
		out = append(out, symbolFinding{
			Pos:   u.Call.Args[2].Pos(),
			Found: s.Rel + " passes a task created with task.WithID to task.NewPeriodic",
			Guidance: Guidance{
				Design: "A task built with task.WithID carries the same ID into every run, so the queue rejects each run after the first as a duplicate",
				Change: "Create the task without task.WithID and let the queue assign IDs",
			},
		})
	}
	for _, opt := range u.Call.Args[3:] {
		if name, ok := calleeName(pass, opt, taskScheduleOpts); ok {
			out = append(out, symbolFinding{
				Pos:   opt.Pos(),
				Found: s.Rel + " passes " + name + " to task.NewPeriodic",
				Guidance: Guidance{
					Design: "A fixed time passes with the first run, so later runs start late or expire on arrival",
					Change: "Remove " + name + " and express the timing in the schedule",
				},
			})
		}
	}
	return out
}

var (
	taskScheduleOpts = knownName("task.WithProcessAt", "task.WithDeadline")
	taskNew          = knownName("task.New", "task.NewJSON", "task.NewProto", "task.NewEncoded", "task.SchemaRegistry.New", "task.SchemaRegistry.NewJSON", "task.SchemaRegistry.NewProto")
	taskWithID       = knownName("task.WithID")
)

func calleeName(pass *analysis.Pass, e ast.Expr, match func(types.Object) (string, bool)) (string, bool) {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return "", false
	}
	fn := typeutil.Callee(pass.TypesInfo, call)
	if fn == nil {
		return "", false
	}
	return match(fn)
}

func newWithID(pass *analysis.Pass, e ast.Expr) bool {
	if _, ok := calleeName(pass, e, taskNew); !ok {
		return false
	}
	for _, arg := range ast.Unparen(e).(*ast.CallExpr).Args {
		if _, ok := calleeName(pass, arg, taskWithID); ok {
			return true
		}
	}
	return false
}

func builtWithID(pass *analysis.Pass, e ast.Expr, stack []ast.Node) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return newWithID(pass, e)
	}
	obj := pass.TypesInfo.Uses[id]
	_, body := enclosingFunc(stack)
	if obj == nil || body == nil {
		return false
	}
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok {
			return !found
		}
		for i, lhs := range as.Lhs {
			lid, ok := lhs.(*ast.Ident)
			if !ok || pass.TypesInfo.ObjectOf(lid) != obj {
				continue
			}
			rhs := as.Rhs[0]
			if len(as.Rhs) == len(as.Lhs) {
				rhs = as.Rhs[i]
			}
			found = found || newWithID(pass, rhs)
		}
		return !found
	})
	return found
}

var runtimeNames = registryRow{
	what:  "runtime name",
	sites: []valueSite{moduleFieldSite("internal/pkg/runtime", "Runtime", "Name"), moduleCallSite("internal/pkg/runtime", "Background", 0)},
	constant: Guidance{
		Design: "A computed name can change between runs and collide unseen, so logs, health checks and shutdown errors lose track of the component",
		Change: "Name the runtime with a const or a string literal",
	},
	unique: Guidance{
		Design: "Lifecycle starts and stops runtimes by name, so a failure or shutdown error points at two components",
		Change: "Give each runtime its own name, such as <ctx>.<job>",
	},
}

var runtimeNameUnique = Rule{
	ID:        "wiring/runtime-name-unique",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: "./internal/pkg/runtime", Symbol: "Runtime"},
	Checks:    "`Runtime.Name` values passed to `runtime.Contribute` are constants or zero-argument calls to a function whose body returns one, unique in the repository",
	Severity:  SeverityError,
	Mechanism: MechRegistry,
	Cost:      CostTypes,
	Scope:     ScopeGlobal,
	Analyzer:  registeredValues("wiring/runtime-name-unique", "Runtime names are constant and unique.", runtimeNames),
	Global:    registryGlobal(runtimeNames),
}

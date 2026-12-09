package rules

import (
	"go/ast"
	"go/types"
	"regexp"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/go-jimu/jimu/internal/project"
)

var handlerNames = registryRow{
	what:  "outbox handler name",
	sites: []valueSite{callSite("outbox.Bind", 1), callSite("outbox.NewHandler", 0), callSite("publish.Bind", 1)},
	constant: Guidance{
		Target: "Outbox handler names are constants, a const or a Name method returning one, because the outbox keys every delivery by its handler name",
		Change: "declare the name as a const and pass it",
	},
	unique: Guidance{
		Target: "Each outbox handler name is unique in the repository, so every handler keeps its own delivery records",
		Change: "rename one handler, and let its old deliveries drain before the rename ships",
	},
}

var handlerNameUnique = Rule{
	ID:        "outbox/handler-name-unique",
	Checks:    "`outbox.Bind`, `outbox.NewHandler` and `publish.Bind` handler names are constants, unique in the repository",
	Severity:  SeverityError,
	Stage:     StageExperimental,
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
		Target: "Idempotency scopes are constants naming one protected operation, because the guard keys every record by scope and key",
		Change: "declare the scope as a const next to the use case and set Scope to it",
	},
	unique: Guidance{
		Target: "Each idempotency scope is unique in the repository, so each operation keeps its own request keys",
		Change: "give each operation its own scope, such as <ctx>.<operation>",
	},
}

var scopeUnique = Rule{
	ID:        "idempotency/scope-unique",
	Checks:    "`idempotency.Request.Scope` is a constant, unique in the repository",
	Severity:  SeverityError,
	Stage:     StageExperimental,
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
		Target: "Inbox consumer names are constants, because the inbox records each processed message per consumer",
		Change: "declare the consumer name as a const and pass it",
	},
	unique: Guidance{
		Target: "Each inbox consumer name is unique in the repository, so each consumer deduplicates its own messages",
		Change: "rename one consumer, such as <ctx>.<handler>",
	},
}

var consumerUnique = Rule{
	ID:        "inbox/consumer-unique",
	Checks:    "`inbox.Within`/`JoinTx`/`Middleware` consumer names are constants, unique in the repository",
	Severity:  SeverityError,
	Stage:     StageExperimental,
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
		Target: "Task kinds are constants, because queues route and decode every task by its kind",
		Change: "write the kind as a string constant in the task.Definition",
	},
	unique: Guidance{
		Target: "Each task kind is unique in the repository, so every task reaches exactly one handler",
		Change: "rename one kind, keeping the <ctx>.<name>.v<N> form",
	},
	local: func(pass *analysis.Pass, m *project.Model) {
		runSymbolPolicy(pass, m, []symbolRow{{match: known("task.NewPeriodic"), where: anywhere, check: periodicFindings}})
	},
}

var kindUniqueAndPeriodic = Rule{
	ID:        "task/kind-unique-and-periodic",
	Checks:    "`task.Definition.Kind` is unique and matches `<ctx>.<name>.v<N>`; `NewPeriodic` gets a task with a fresh ID per run and its schedule alone, free of `WithProcessAt`, `WithDeadline` and `WithID`",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechRegistry,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapTasks},
	Scope:     ScopeGlobal,
	Analyzer:  registeredValues("task/kind-unique-and-periodic", "Task kinds are unique and versioned; periodic tasks follow their schedule.", taskKinds),
	Global:    registryGlobal(taskKinds),
}

func taskKindFormat(ctx, value string) (Guidance, bool) {
	prefix, owner := `[a-z][a-z0-9_]*`, "<ctx>"
	if ctx != "" {
		prefix, owner = regexp.QuoteMeta(ctx), ctx
	}
	if regexp.MustCompile(`^` + prefix + `\.[a-z][a-z0-9]*([-_][a-z0-9]+)*\.v[1-9][0-9]*$`).MatchString(value) {
		return Guidance{}, false
	}
	return Guidance{
		Target: "Task kinds read <ctx>.<name>.v<N>, naming the owning context, the job and the payload version",
		Change: `rename the kind to "` + owner + `.<name>.v1"`,
	}, true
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
				Target: "Each run of a periodic task gets its own ID, so the queue accepts every occurrence",
				Change: "create the task without task.WithID and let the queue assign IDs",
			},
		})
	}
	for _, opt := range u.Call.Args[3:] {
		if name, ok := calleeName(pass, opt, taskScheduleOpts); ok {
			out = append(out, symbolFinding{
				Pos:   opt.Pos(),
				Found: s.Rel + " passes " + name + " to task.NewPeriodic",
				Guidance: Guidance{
					Target: "A periodic task runs when its schedule fires, with per-run limits such as WithTimeout or WithMaxRetry",
					Change: "remove " + name + " and express the timing in the schedule",
				},
			})
		}
	}
	return out
}

var (
	taskScheduleOpts = known("task.WithProcessAt", "task.WithDeadline")
	taskNew          = known("task.New")
	taskWithID       = known("task.WithID")
)

func calleeName(pass *analysis.Pass, e ast.Expr, match func(*project.Model, types.Object) (string, bool)) (string, bool) {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return "", false
	}
	fn := typeutil.Callee(pass.TypesInfo, call)
	if fn == nil {
		return "", false
	}
	return match(nil, fn)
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
	sites: []valueSite{moduleFieldSite("internal/pkg", "Runtime", "Name"), moduleCallSite("internal/pkg", "Background", 0)},
	constant: Guidance{
		Target: "Runtime names are constants, so logs, health checks and shutdown errors name each component the same way on every start",
		Change: "pass a const or a string literal as the runtime name",
	},
	unique: Guidance{
		Target: "Each runtime contributed to pkg.Lifecycle has a unique name, so a failure names exactly one component",
		Change: "rename one of the runtimes",
	},
	local: goAndInitFindings,
}

var noGoOrInitInBusiness = Rule{
	ID:        "lifecycle/no-go-or-init-in-business",
	Checks:    "`internal/business` runs background work as runtimes contributed through `pkg.Contribute` and sets up state in constructors, free of `go` statements and `init()`; `Runtime.Name` values are unique",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechRegistry,
	Cost:      CostTypes,
	Scope:     ScopeGlobal,
	Analyzer:  registeredValues("lifecycle/no-go-or-init-in-business", "Background work and setup follow the service lifecycle.", runtimeNames),
	Global:    registryGlobal(runtimeNames),
}

func goAndInitFindings(pass *analysis.Pass, m *project.Model) {
	for _, f := range moduleFiles(pass, m) {
		if f.Test || f.Role.Area != project.AreaBusiness {
			continue
		}
		for _, decl := range f.File.Decls {
			if fd, ok := decl.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Name.Name == "init" {
				pass.Reportf(fd.Name.Pos(), "%s", Message(f.Rel+" declares func init", Guidance{
					Target: "A context sets up state in constructors that fx calls in the order the module declares",
					Change: "move the setup into a constructor and provide it from " + f.Role.Context + ".go",
				}))
			}
		}
		ast.Inspect(f.File, func(n ast.Node) bool {
			if g, ok := n.(*ast.GoStmt); ok {
				pass.Reportf(g.Pos(), "%s", Message(f.Rel+" starts a goroutine", Guidance{
					Target: "Background work runs as a runtime contributed through pkg.Contribute, so it starts, drains and stops with the service",
					Change: "move the loop into a runtime contributed from internal/pkg, or hand the work to a task or an outbox handler",
				}))
			}
			return true
		})
	}
}

package cli

import (
	"fmt"
	"io"
	"runtime/debug"

	"github.com/go-jimu/jimu/internal/add"
	"github.com/go-jimu/jimu/internal/contract"
	"github.com/go-jimu/jimu/internal/create"
	"github.com/go-jimu/jimu/internal/toolchain"
)

// Exit codes returned by Run.
const (
	ExitOK      = 0
	ExitFailure = 1
	ExitUsage   = 2
)

const statusURL = "https://github.com/go-jimu/jimu/blob/master/docs/rules.md"

// Env is everything a command reads besides its arguments.
type Env struct {
	Stdout io.Writer
	Stderr io.Writer
	Go     create.Go
	Jimu   create.Jimu
	Tools  add.Tools
}

type command struct {
	name    string
	summary string
	run     func(env Env, args []string) int
}

var commands = []command{
	{name: "new", summary: "Create a service from the embedded skeleton.", run: runNew},
	{name: "add", summary: "Add a bounded context to the service.", run: runAdd},
	{name: "lint", summary: "Check the service against the go-jimu conventions.", run: notImplemented("lint")},
	{name: "explain", summary: "Explain a rule, a rule group or a design topic.", run: notImplemented("explain")},
}

// Run executes the subcommand named by args[0] in the process environment and returns the exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	return Env{
		Stdout: stdout,
		Stderr: stderr,
		Go:     toolchain.Go{},
		Jimu:   create.Jimu{Version: buildVersion()},
		Tools:  add.Tools{Git: toolchain.Git{}, Buf: toolchain.Buf{}, Go: toolchain.Go{}, Contract: contract.Load},
	}.Run(args)
}

// Run executes the subcommand named by args[0] in env and returns the exit code.
func (env Env) Run(args []string) int {
	if len(args) == 0 {
		writeUsage(env.Stderr)
		return ExitUsage
	}
	switch args[0] {
	case "help", "-h", "-help", "--help":
		writeUsage(env.Stdout)
		return ExitOK
	}
	for _, c := range commands {
		if c.name == args[0] {
			return c.run(env, args[1:])
		}
	}
	fmt.Fprintf(env.Stderr, "jimu: unknown command %q\n\n", args[0])
	writeUsage(env.Stderr)
	return ExitUsage
}

func buildVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return info.Main.Version
}

func writeUsage(w io.Writer) {
	fmt.Fprint(w, "Usage: jimu <command> [flags]\n\nCommands:\n")
	for _, c := range commands {
		fmt.Fprintf(w, "  %-8s %s\n", c.name, c.summary)
	}
}

func notImplemented(name string) func(Env, []string) int {
	return func(env Env, _ []string) int {
		fmt.Fprintf(env.Stderr, "jimu %s is not implemented yet; see %s\n", name, statusURL)
		return ExitUsage
	}
}

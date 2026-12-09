package cli

import (
	"fmt"
	"io"
)

// Exit codes returned by Run.
const (
	ExitOK      = 0
	ExitFailure = 1
	ExitUsage   = 2
)

const statusURL = "https://github.com/go-jimu/jimu/blob/master/docs/rules.md"

type command struct {
	name    string
	summary string
	run     func(args []string, stdout, stderr io.Writer) int
}

var commands = []command{
	{name: "new", summary: "Create a service from the embedded skeleton.", run: notImplemented("new")},
	{name: "add", summary: "Add a bounded context to the service.", run: notImplemented("add")},
	{name: "lint", summary: "Check the service against the go-jimu conventions.", run: notImplemented("lint")},
	{name: "explain", summary: "Explain a rule, a rule group or a design topic.", run: notImplemented("explain")},
}

// Run executes the subcommand named by args[0] and returns the process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		writeUsage(stderr)
		return ExitUsage
	}
	switch args[0] {
	case "help", "-h", "-help", "--help":
		writeUsage(stdout)
		return ExitOK
	}
	for _, c := range commands {
		if c.name == args[0] {
			return c.run(args[1:], stdout, stderr)
		}
	}
	fmt.Fprintf(stderr, "jimu: unknown command %q\n\n", args[0])
	writeUsage(stderr)
	return ExitUsage
}

func writeUsage(w io.Writer) {
	fmt.Fprint(w, "Usage: jimu <command> [flags]\n\nCommands:\n")
	for _, c := range commands {
		fmt.Fprintf(w, "  %-8s %s\n", c.name, c.summary)
	}
}

func notImplemented(name string) func([]string, io.Writer, io.Writer) int {
	return func(_ []string, _, stderr io.Writer) int {
		fmt.Fprintf(stderr, "jimu %s is not implemented yet; see %s\n", name, statusURL)
		return ExitUsage
	}
}

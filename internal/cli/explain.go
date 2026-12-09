package cli

import (
	"errors"
	"fmt"

	"github.com/go-jimu/jimu/internal/explain"
)

func runExplain(env Env, args []string) int {
	if len(args) > 1 {
		fmt.Fprintln(env.Stderr, "jimu explain takes one rule, group or topic; go tool jimu explain lists them all")
		return ExitUsage
	}
	name := ""
	if len(args) == 1 {
		name = args[0]
	}
	if err := explain.Write(env.Stdout, name); err != nil {
		if errors.Is(err, explain.ErrUnknown) {
			fmt.Fprintf(env.Stderr, "jimu explain: %v; go tool jimu explain lists every rule, group and topic\n", err)
			return ExitUsage
		}
		fmt.Fprintf(env.Stderr, "jimu explain: %v\n", err)
		return ExitFailure
	}
	return ExitOK
}

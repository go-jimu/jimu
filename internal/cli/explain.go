package cli

import (
	"errors"
	"fmt"

	"github.com/go-jimu/jimu/internal/explain"
)

func runExplain(env Env, args []string) int {
	if len(args) > 1 {
		fmt.Fprintln(env.Stderr, "jimu explain takes one name: a rule, group, document or topic; go tool jimu explain lists them")
		return ExitUsage
	}
	name := ""
	if len(args) == 1 {
		name = args[0]
	}
	if err := explain.Write(env.Stdout, name); err != nil {
		if errors.Is(err, explain.ErrUnknown) {
			fmt.Fprintf(env.Stderr, "jimu explain: %v; go tool jimu explain lists the documents, topics and rule groups\n", err)
			return ExitUsage
		}
		fmt.Fprintf(env.Stderr, "jimu explain: %v\n", err)
		return ExitFailure
	}
	return ExitOK
}

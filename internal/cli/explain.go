package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/go-jimu/jimu/internal/explain"
)

func runExplain(args []string, stdout, stderr io.Writer) int {
	if len(args) > 1 {
		fmt.Fprintln(stderr, "jimu explain takes one rule, group or topic; go tool jimu explain lists them all")
		return ExitUsage
	}
	name := ""
	if len(args) == 1 {
		name = args[0]
	}
	if err := explain.Write(stdout, name); err != nil {
		if errors.Is(err, explain.ErrUnknown) {
			fmt.Fprintf(stderr, "jimu explain: %v; go tool jimu explain lists every rule, group and topic\n", err)
			return ExitUsage
		}
		fmt.Fprintf(stderr, "jimu explain: %v\n", err)
		return ExitFailure
	}
	return ExitOK
}

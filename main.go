// Command jimu creates go-jimu services and keeps them to the go-jimu
// conventions: new and add scaffold, lint checks, explain documents.
//
// A service runs it as a Go tool pinned in its go.mod (go tool jimu); a new
// service starts with go run github.com/go-jimu/jimu@latest new <module>.
package main

import (
	"os"

	"github.com/go-jimu/jimu/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}

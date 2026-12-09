// Package cli dispatches jimu's subcommands and owns its output contract.
//
// Results go to stdout and diagnostics to stderr. Run returns ExitOK on
// success, ExitFailure when a check or verification fails, and ExitUsage for
// a usage or environment error, such as an unknown command or a missing tool.
// Every input is a flag: no command prompts.
package cli

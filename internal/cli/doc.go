// Package cli dispatches jimu's subcommands and owns its output contract.
//
// Results go to stdout and diagnostics to stderr. Run returns ExitOK on
// success, ExitFailure when a check or verification fails, and ExitUsage for
// a usage or environment error, such as an unknown command or a missing tool.
// Every input is a flag or a positional argument, in any order; no command
// prompts. With --json a command prints its result as one JSON object on
// stdout and a failure as {"error": ..., "code": ...} on stderr.
//
// Env carries what a command reads besides its arguments (output streams,
// the go toolchain, the jimu version to pin), so tests run commands in
// process.
package cli

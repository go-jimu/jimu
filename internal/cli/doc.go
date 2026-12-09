// Package cli dispatches jimu's subcommands and owns its output contract.
//
// Results go to stdout and diagnostics to stderr. Run returns ExitOK on
// success, ExitFailure when a check or verification fails, and ExitUsage for
// a usage or environment error, such as an unknown command or a missing tool.
// Every input is a flag: no command prompts.
//
// lint's findings are its result and go to stdout, one per line or, with
// --json, as one JSON object; load errors and warnings about the run go to
// stderr, as JSON lines with --json. lint exits 1 when an error-severity
// finding or exemption problem remains, and 2 for an invalid jimu.lint.json.
// explain exits 2 for a name that is no rule, group or topic.
package cli

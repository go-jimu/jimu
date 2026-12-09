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
//
// lint's findings are its result and go to stdout, one per line or, with
// --json, as one JSON object; load errors and warnings about the run go to
// stderr, as JSON lines with --json. lint exits 1 when an error-severity
// finding or exemption problem remains, and 2 for an invalid jimu.lint.json.
// lint --fix rewrites source files with the fixes rules mark safe, then
// lints again; the result is that second run plus the number fixed.
// explain exits 2 for a name that is no rule, group, document or topic. lint caches
// results in os.UserCacheDir()/jimu, or in JIMU_CACHE (off disables it),
// keyed by the released jimu version or, for other builds, the executable's
// hash.
package cli

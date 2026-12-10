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
// new --database takes mysql, the default, or postgresql; another name exits
// 2, as an unknown capability does. add has no database flag: it renders on
// the database the service runs on.
//
// add takes what it adds as its first argument, context or capability, then
// that command's own flags and name. add capability prints the changes it
// made and, with --context, the capability's guide for that context, as
// Markdown after the result or as the guide field of the JSON object; on a
// service that has the capability it changes nothing and exits 0.
//
// lint's findings are its result and go to stdout, one per line or, with
// --json, as one JSON object; load errors and warnings about the run go to
// stderr, as JSON lines with --json. lint reports findings and leaves
// every change to the source to the caller. It exits 1 when an
// error-severity finding, an exemption problem or a package that fails to
// load remains, and 2 for a usage or environment error: an unknown flag or
// --rules entry, a --base git cannot resolve, an invalid jimu.lint.json, an
// expired exemption under CI=true without a merge-base to judge it, and a
// rule that runs an external tool or the network and cannot run here
// (contract/breaking, the health rules), which stops only that rule after
// the other findings are printed. lint caches results in
// os.UserCacheDir()/jimu, or in JIMU_CACHE (off disables it), keyed by the
// released jimu version or, for other builds, the executable's hash.
//
// explain exits 2 for a name that is no rule, group, document or topic.
//
// feedback prints and sends nothing: without a kind it lists the kinds, and
// with one it prints the guide to sending that feedback, or with --json the
// kind, repository, title, body and guide as one object. It exits 2 for an
// unknown kind.
package cli

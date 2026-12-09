// Package plan holds the file operations of new and add, computed in full
// before any is written, so --dry-run prints exactly what a run writes.
//
// Apply creates Files and Dirs, which must not exist, so nothing is
// overwritten; the only files it changes are Edits, whose originals it keeps,
// and Preserve names files later commands (go get) may change. Rollback
// undoes a run whose later steps (go mod tidy, go get, go build, buf
// generate) failed: it removes every directory Apply created, including files
// other commands added there, and every file Apply created in a directory
// that already existed, then restores every edited or preserved file byte for
// byte, deleting one that did not exist before.
package plan

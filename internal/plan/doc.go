// Package plan holds the file operations of new and add, computed in full
// before any is written, so --dry-run prints exactly what a run writes.
//
// Apply only creates: a path that already exists fails the run, so nothing is
// overwritten. Rollback undoes a run whose later steps (go mod tidy, go build,
// buf generate) failed: it removes every directory Apply created, including
// files other commands added there, and every file Apply created in a
// directory that already existed.
package plan

// Package task runs the task worker.
package task

import (
	"log/slog"

	"github.com/go-jimu/components/task"
)

// Wrap chains the middleware.
func Wrap(h task.Handler, logger *slog.Logger) (task.Handler, task.Handler) {
	good := task.Chain(h, task.Logging(logger), task.Observing(nil), task.Recover()) // allowed
	bad := task.Chain(h, task.Recover(), task.Logging(logger))                       // want `task.Logging runs inside task.Recover`
	return good, bad
}

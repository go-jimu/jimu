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

// Middleware lists the worker's middleware for a caller to spread into task.Chain.
func Middleware(logger *slog.Logger) ([]task.Middleware, []task.Middleware) {
	good := []task.Middleware{task.Observing(nil), task.Logging(logger), task.Recover()} // allowed
	bad := []task.Middleware{
		task.Recover(),
		task.Observing(nil), // want `task.Observing runs inside task.Recover`
	}
	return good, bad
}

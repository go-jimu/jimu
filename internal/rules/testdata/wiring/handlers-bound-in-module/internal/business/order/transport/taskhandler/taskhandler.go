// Package taskhandler handles the tasks of the order context and binds its own handlers.
package taskhandler

import (
	"context"

	"github.com/go-jimu/components/task"
	"go.uber.org/fx"
)

// Due is a payload.
type Due struct{}

// Sweep handles sweep tasks.
type Sweep struct{}

// NewSweep creates the handler.
func NewSweep() *Sweep { return &Sweep{} }

// Handle handles one task.
func (h *Sweep) Handle(ctx context.Context, t task.Task, due *Due) error { return nil }

// Archive handles archive tasks.
type Archive struct{}

// NewArchive creates the handler.
func NewArchive() *Archive { return &Archive{} }

// Handle handles one task.
func (h *Archive) Handle(ctx context.Context, t task.Task, due *Due) error { return nil }

// Bind binds the sweep.
func Bind(schemas *task.SchemaRegistry, registrar task.Registrar, sweep *Sweep) error {
	return task.Bind(schemas, registrar, task.Definition{}, sweep.Handle)
}

// Params are the handlers RegisterArchive takes.
type Params struct {
	fx.In
	Archive *Archive
}

// RegisterArchive binds the archive.
func RegisterArchive(schemas *task.SchemaRegistry, registrar task.Registrar, params Params) error {
	return task.Bind(schemas, registrar, task.Definition{}, params.Archive.Handle)
}

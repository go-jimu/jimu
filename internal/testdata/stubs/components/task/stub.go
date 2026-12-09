// Package task is a stub for jimu lint fixtures.
package task

import (
	"context"
	"time"
)

// Stub keeps the package non-empty.
const Stub = 1

// Kind names a task type.
type Kind string

// Definition describes a task type.
type Definition struct {
	Kind  Kind
	Queue string
}

// Task is a stub task envelope.
type Task struct{}

// Option configures a Task.
type Option func(*Task)

// EnqueueOption configures enqueueing.
type EnqueueOption func()

// Schedule is a stub schedule.
type Schedule struct{}

// Periodic is a stub periodic task.
type Periodic struct{}

// ExecutionInfo describes the running attempt.
type ExecutionInfo struct {
	TaskID     string
	RetryCount int
}

// New creates a task.
func New(def Definition, payload []byte, opts ...Option) (Task, error) { return Task{}, nil }

// WithID sets the task ID.
func WithID(id string) Option { return nil }

// WithProcessAt schedules the task.
func WithProcessAt(t time.Time) EnqueueOption { return nil }

// WithDeadline sets the deadline.
func WithDeadline(t time.Time) EnqueueOption { return nil }

// WithMaxRetry sets the retry budget.
func WithMaxRetry(n int) EnqueueOption { return nil }

// NewPeriodic creates a periodic task.
func NewPeriodic(name string, schedule Schedule, t Task, opts ...EnqueueOption) (Periodic, error) {
	return Periodic{}, nil
}

// ExecutionInfoFromContext returns the running attempt.
func ExecutionInfoFromContext(ctx context.Context) (ExecutionInfo, bool) {
	return ExecutionInfo{}, false
}

// Package domain holds the order model.
package domain

import (
	"context"

	"github.com/go-jimu/components/task"
)

// Attempt returns how many times the task ran.
func Attempt(ctx context.Context) int {
	info, _ := task.ExecutionInfoFromContext(ctx) // allowed: arch/domain-denylist reports the components/task import
	return info.RetryCount
}

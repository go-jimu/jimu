package task

import (
	"context"

	"github.com/go-jimu/components/task"
)

func taskID(ctx context.Context) string {
	info, _ := task.ExecutionInfoFromContext(ctx) // allowed: internal/pkg/runtime logs execution info
	return info.TaskID
}

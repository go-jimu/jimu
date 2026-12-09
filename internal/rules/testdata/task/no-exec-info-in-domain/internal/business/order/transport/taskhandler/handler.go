package taskhandler

import (
	"context"

	"github.com/go-jimu/components/task"
)

func attempt(ctx context.Context) int {
	info, _ := task.ExecutionInfoFromContext(ctx) // allowed: the handler logs the attempt
	return info.RetryCount
}

package task

import (
	"context"

	"github.com/go-jimu/components/task"
)

// Expire expires stale orders.
func Expire(ctx context.Context) bool {
	info, _ := task.ExecutionInfoFromContext(ctx) // want `internal/business/order/application/task calls task\.ExecutionInfoFromContext\. Execution info`
	return info.RetryCount > 3
}

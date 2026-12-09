package task

import "github.com/go-jimu/components/task"

// Remind reminds customers.
var Remind = task.Definition{Kind: "order.expire-stale.v1"} // global `internal/business/order/application/task registers task kind "order.expire-stale.v1", also registered at internal/business/order/application/task/expire.go:\d+`

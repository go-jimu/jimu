package task

import (
	"time"

	"github.com/go-jimu/components/task"
)

// ExpireOrders expires stale orders.
var ExpireOrders = task.Definition{Kind: "order.expire-stale.v1"} // global `internal/business/order/application/task registers task kind "order.expire-stale.v1", also registered at internal/business/order/application/task/remind.go:\d+\. Two definitions with one kind`

// SendReceipt sends a receipt.
var SendReceipt = task.Definition{Kind: "order.send_receipt.v2", Queue: "low"} // allowed

// RemindInvoice uses several segments between context and version.
var RemindInvoice = task.Definition{Kind: "order.invoice.reminder.v1"} // allowed

// Archive archives orders.
var Archive = task.Definition{Kind: "billing.archive.v1"} // want `internal/business/order/application/task registers task kind "billing\.archive\.v1" with task\.Definition\.Kind\. The task queue routes and retries by kind.*Rename the kind to "order\.archive\.v1"`

// Unversioned is missing its version.
var Unversioned = task.Definition{Kind: "order.unversioned"} // want `registers task kind "order\.unversioned".*Rename the kind to "order\.unversioned\.v1"`

// Schedule registers the periodic tasks.
func Schedule(schedule task.Schedule, at time.Time) error {
	nightly, err := task.New(ExpireOrders, nil) // allowed
	if err != nil {
		return err
	}
	if _, err := task.NewPeriodic("order.nightly", schedule, nightly, task.WithMaxRetry(3)); err != nil { // allowed
		return err
	}
	fixed, err := task.New(SendReceipt, nil, task.WithID("receipt"))
	if err != nil {
		return err
	}
	if _, err := task.NewPeriodic("order.receipt", schedule, fixed); err != nil { // want `passes a task created with task\.WithID to task\.NewPeriodic\. A task built with task\.WithID carries the same ID`
		return err
	}
	_, err = task.NewPeriodic("order.at", schedule, nightly, task.WithProcessAt(at), task.WithDeadline(at)) // want `passes task\.WithProcessAt to task\.NewPeriodic` `passes task\.WithDeadline to task\.NewPeriodic`
	return err
}

package application

import "github.com/go-jimu/components/idempotency"

const placeOrderScope = "order.place"

func requests(key, scope string) []idempotency.Request {
	return []idempotency.Request{
		{Scope: placeOrderScope, Key: key},           // global `internal/business/order/application registers idempotency scope "order.place", also registered at internal/business/billing/application/application.go:\d+`
		{Scope: "order.cancel", Key: key},            // allowed
		{Scope: "order." + scope, Key: key},          // want `internal/business/order/application passes a computed idempotency scope to idempotency\.Request\.Scope\. The guard keys every record by scope`
		idempotency.Request{"order.refund", key, ""}, // allowed: positional fields count too
	}
}

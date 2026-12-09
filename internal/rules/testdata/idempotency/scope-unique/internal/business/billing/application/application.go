package application

import "github.com/go-jimu/components/idempotency"

func request(key string) idempotency.Request {
	return idempotency.Request{Scope: "order.place", Key: key} // global `internal/business/billing/application registers idempotency scope "order.place", also registered at internal/business/order/application/application.go:\d+`
}

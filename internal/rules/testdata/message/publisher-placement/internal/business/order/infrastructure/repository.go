package infrastructure

import "github.com/go-jimu/components/message"

type orderRepository struct {
	publisher message.Publisher // want `internal/business/order/infrastructure uses message\.Publisher\. Business code publishes integration messages itself`
}

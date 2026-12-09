package billing

import (
	"context"

	"github.com/go-jimu/components/event/outbox"

	"example.com/svc/internal/business/order/domain"
)

func bind(relay *outbox.Outbox) error {
	return outbox.Bind(relay, "order.count-placed", func(ctx context.Context, e domain.OrderPlaced) error { return nil }) // global `internal/business/billing registers outbox handler name "order.count-placed", also registered at internal/business/order/order.go:\d+`
}

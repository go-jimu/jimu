package application

import (
	"context"

	"github.com/go-jimu/components/idempotency"
)

// PlaceResult is the stored outcome of PlaceOrder.
type PlaceResult struct {
	OrderID string `json:"order_id"`
	Lines   []Line `json:"lines"`
}

// Line is one order line.
type Line struct {
	SKU      string `json:"sku"`
	Quantity int
}

// CancelResult is the stored outcome of CancelOrder.
type CancelResult struct {
	OrderID string `json:"order_id"`
}

// Application runs the order use cases.
type Application struct {
	guard *idempotency.Guard
}

// PlaceOrder places an order once per request.
func (a *Application) PlaceOrder(ctx context.Context, req idempotency.Request) (PlaceResult, error) {
	res, _, err := idempotency.DoWithin(ctx, a.guard, req, func(ctx context.Context) (PlaceResult, error) { // want `internal/business/order/application stores PlaceResult from idempotency\.DoWithin, whose fields Line\.Quantity lack json tags\. The stored snapshot's keys follow the Go field names`
		return PlaceResult{}, nil
	})
	return res, err
}

// CancelOrder cancels an order once per request.
func (a *Application) CancelOrder(ctx context.Context, req idempotency.Request) (*CancelResult, error) {
	res, _, err := idempotency.Do(ctx, a.guard, req, func(ctx context.Context) (*CancelResult, error) { // allowed
		return &CancelResult{}, nil
	})
	return res, err
}

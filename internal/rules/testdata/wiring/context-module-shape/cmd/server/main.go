// Command server runs the service.
package main

import (
	"go.uber.org/fx"

	"example.com/svc/internal/app"
	"example.com/svc/internal/business/billing"
	"example.com/svc/internal/business/order"
)

func main() {
	fx.New(order.Module, billing.Module, app.Options()).Run()
}

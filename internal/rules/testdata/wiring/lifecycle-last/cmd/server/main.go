// Command server runs the service.
package main

import (
	"go.uber.org/fx"

	"example.com/svc/internal/business/order"
	"example.com/svc/internal/jimu"
)

func application() fx.Option {
	return fx.Options(
		jimu.Module,
		order.Module,
		jimu.Lifecycle, // allowed
	)
}

func broken() fx.Option {
	return fx.Options(
		jimu.Module,
		jimu.Lifecycle, // want `jimu.Lifecycle comes before order.Module`
		order.Module,
	)
}

func main() {
	fx.New(application(), broken()).Run()
}

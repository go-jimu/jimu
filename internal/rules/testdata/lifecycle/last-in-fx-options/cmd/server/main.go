// Command server runs the service.
package main

import (
	"go.uber.org/fx"

	"example.com/svc/internal/business/order"
	"example.com/svc/internal/pkg"
)

func application() fx.Option {
	return fx.Options(
		pkg.Module,
		order.Module,
		pkg.Lifecycle, // allowed
	)
}

func broken() fx.Option {
	return fx.Options(
		pkg.Module,
		pkg.Lifecycle, // want `pkg.Lifecycle comes before order.Module`
		order.Module,
	)
}

func main() {
	fx.New(application(), broken()).Run()
}

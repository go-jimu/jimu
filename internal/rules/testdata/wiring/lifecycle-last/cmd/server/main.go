// Command server runs the service.
package main

import (
	"go.uber.org/fx"

	"example.com/svc/internal/business/order"
	"example.com/svc/internal/pkg/runtime"
)

func application() fx.Option {
	return fx.Options(
		runtime.Module,
		order.Module,
		runtime.Lifecycle, // allowed
	)
}

func broken() fx.Option {
	return fx.Options(
		runtime.Module,
		runtime.Lifecycle, // want `runtime.Lifecycle comes before order.Module`
		order.Module,
	)
}

func brokenNested() fx.Option {
	return fx.Options(
		runtime.Module,
		fx.Options(runtime.Lifecycle), // want `runtime.Lifecycle comes before order.Module`
		order.Module,
	)
}

func main() {
	fx.New(application(), broken(), brokenNested()).Run()
}

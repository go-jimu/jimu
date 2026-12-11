// Command server runs the service.
package main

import (
	"go.uber.org/fx"

	"example.com/svc/internal/app"
	"example.com/svc/internal/pkg/runtime"
	"example.com/svc/internal/pkg/runtime/messagebus"
)

func main() {
	fx.New(runtime.Module, messagebus.Module, app.Options()).Run()
}

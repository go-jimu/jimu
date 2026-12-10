// Command server runs the service.
package main

import (
	"go.uber.org/fx"

	"example.com/svc/internal/app"
	"example.com/svc/internal/pkg"
	"example.com/svc/internal/pkg/messagebus"
)

func main() {
	fx.New(pkg.Module, messagebus.Module, app.Options()).Run()
}

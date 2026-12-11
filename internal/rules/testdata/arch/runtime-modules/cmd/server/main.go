// Command server runs the service.
package main

import (
	"go.uber.org/fx"

	"example.com/svc/internal/app"
	"example.com/svc/internal/jimu"
	"example.com/svc/internal/jimu/messagebus"
)

func main() {
	fx.New(jimu.Module, messagebus.Module, app.Options()).Run()
}

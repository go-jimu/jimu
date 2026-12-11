// Command worker runs the consumers, whose topics the message bus derives from the bound handlers.
package main

import (
	"example.com/svc/internal/pkg/runtime/messagebus"
	"go.uber.org/fx"
)

// Option holds each component's configuration section.
type Option struct {
	fx.Out
	Kafka messagebus.Option `yaml:"kafka"` // allowed
}

func main() {}

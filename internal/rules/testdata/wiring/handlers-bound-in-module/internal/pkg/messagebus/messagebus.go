// Package messagebus consumes the messages every context binds.
package messagebus

import (
	"github.com/go-jimu/components/message"
	"go.uber.org/fx"
)

// Binding binds the handlers of a context to the subscriber it is given.
type Binding func(message.Subscriber) error

// Handlers contributes the Binding the constructor returns.
func Handlers(constructor any) fx.Option { return fx.Provide(constructor) }

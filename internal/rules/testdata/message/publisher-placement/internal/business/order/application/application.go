package application

import "github.com/go-jimu/components/message"

// Application runs the order use cases.
type Application struct {
	publisher message.Publisher // allowed: arch/core-no-contrib-or-sdk reports the components/message import in application
}

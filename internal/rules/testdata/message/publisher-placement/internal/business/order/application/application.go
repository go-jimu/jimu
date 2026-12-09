package application

import "github.com/go-jimu/components/message"

// Application runs the order use cases.
type Application struct {
	publisher message.Publisher // want `internal/business/order/application uses message\.Publisher`
}

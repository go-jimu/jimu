package infrastructure

import "github.com/go-jimu/components/message"

type billingCommands struct {
	publisher message.Publisher // allowed: a Port adapter may send commands to another service
}

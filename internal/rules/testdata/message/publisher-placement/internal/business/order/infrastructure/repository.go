package infrastructure

import "github.com/go-jimu/components/message"

type orderRepository struct {
	publisher message.Publisher // allowed: infrastructure adapts message.Publisher
}

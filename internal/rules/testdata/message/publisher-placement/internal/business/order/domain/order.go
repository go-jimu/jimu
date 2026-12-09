package domain

import "github.com/go-jimu/components/message"

// Order is the order aggregate.
type Order struct {
	publisher message.Publisher // allowed: arch/domain-denylist reports the components/message import in domain
}

package connectrpc

import "github.com/go-jimu/components/message"

// Handler serves the order API.
type Handler struct {
	publisher message.Publisher // want `internal/business/order/transport/connectrpc uses message\.Publisher`
}

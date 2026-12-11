package messagebus

import "github.com/go-jimu/components/message"

// Producing is the publisher internal/pkg/runtime provides.
type Producing struct {
	Publisher message.Publisher // allowed
}

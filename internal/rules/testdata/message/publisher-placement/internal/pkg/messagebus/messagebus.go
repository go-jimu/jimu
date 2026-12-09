package messagebus

import "github.com/go-jimu/components/message"

// Producing is the publisher internal/pkg provides.
type Producing struct {
	Publisher message.Publisher // allowed
}

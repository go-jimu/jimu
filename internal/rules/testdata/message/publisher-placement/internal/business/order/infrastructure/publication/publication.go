package publication

import "github.com/go-jimu/components/message"

// Bind registers the order publications.
func Bind(publisher message.Publisher) error { // allowed
	return nil
}

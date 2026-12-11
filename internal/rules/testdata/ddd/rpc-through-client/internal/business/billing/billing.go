// Package billing is the billing context.
package billing

import (
	"example.com/svc/gen/billingv1connect"
)

// Register mounts the handler.
func Register(handler billingv1connect.CredentialServiceHandler) { // allowed: the root package registers the handler
	billingv1connect.RegisterCredentialServiceHandler(handler)
}

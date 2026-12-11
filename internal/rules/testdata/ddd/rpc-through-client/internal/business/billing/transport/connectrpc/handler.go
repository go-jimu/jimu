// Package connectrpc serves the billing contracts.
package connectrpc

import "example.com/svc/gen/billingv1connect"

// Handler serves CredentialService.
type Handler struct {
	billingv1connect.UnimplementedCredentialServiceHandler
}

var _ billingv1connect.CredentialServiceHandler = (*Handler)(nil) // allowed: transport implements the handler

// Reveal returns the credential.
func (*Handler) Reveal(string) (string, error) { return "", nil }

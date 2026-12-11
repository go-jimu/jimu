// Package billingv1connect stands in for generated connect code.
package billingv1connect

// CredentialServiceHandler is the generated service interface.
type CredentialServiceHandler interface {
	Reveal(id string) (string, error)
}

// CredentialServiceClient is the generated client interface, with the methods of the handler.
type CredentialServiceClient interface {
	Reveal(id string) (string, error)
}

// UnimplementedCredentialServiceHandler answers unimplemented.
type UnimplementedCredentialServiceHandler struct{}

// RegisterCredentialServiceHandler mounts the handler.
func RegisterCredentialServiceHandler(h CredentialServiceHandler) {}

// Package infrastructure adapts the order context's Ports.
package infrastructure

import (
	"example.com/svc/gen/billingv1connect"
	"example.com/svc/internal/business/order/domain"
)

type direct struct {
	handler billingv1connect.CredentialServiceHandler // want `infrastructure names billingv1connect\.CredentialServiceHandler, the serving side of an RPC contract\. The code calls the handler of a contract as a Go value.*Depend on billingv1connect\.CredentialServiceClient in a Port adapter`
}

// NewDirect calls billing's handler as a Go value.
func NewDirect(handler billingv1connect.CredentialServiceHandler) domain.Credentials {
	return direct{handler: handler}
}

func (d direct) Reveal(id string) (string, error) { return d.handler.Reveal(id) }

type credentials struct {
	client billingv1connect.CredentialServiceClient // allowed: the adapter calls the contract through its client
}

// NewCredentials creates the domain.Credentials of billing's CredentialService.
func NewCredentials(client billingv1connect.CredentialServiceClient) domain.Credentials {
	return credentials{client: client}
}

func (c credentials) Reveal(id string) (string, error) { return c.client.Reveal(id) }

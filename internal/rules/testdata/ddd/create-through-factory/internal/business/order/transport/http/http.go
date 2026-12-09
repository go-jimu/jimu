// Package http serves orders.
package http

import (
	"encoding/json"
	"io"

	"example.com/svc/internal/business/order/domain"
)

// decodeCustomer decodes a customer straight into the domain type.
func decodeCustomer(body io.Reader) (domain.Customer, error) {
	var c domain.Customer // want `var c declares a zero domain.Customer outside domain without its factory.*\(NewCustomer\)`
	err := json.NewDecoder(body).Decode(&c)
	return c, err
}

type customerRequest struct {
	Name string `json:"name"`
}

// decodeCustomerRequest decodes the request and creates the customer through its factory.
func decodeCustomerRequest(body io.Reader) (*domain.Customer, error) {
	var req customerRequest // allowed: a transport type
	if err := json.NewDecoder(body).Decode(&req); err != nil {
		return nil, err
	}
	return domain.NewCustomer(req.Name), nil
}

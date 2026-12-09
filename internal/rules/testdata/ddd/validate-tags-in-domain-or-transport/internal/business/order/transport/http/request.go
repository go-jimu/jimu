// Package http serves orders over plain HTTP.
package http

// placeOrderRequest is the request body of POST /orders.
type placeOrderRequest struct {
	Email    string `json:"email" validate:"required,email"`  // allowed: a wire-format check on a transport request
	Quantity int    `json:"quantity" validate:"min=1,max=99"` // allowed
}

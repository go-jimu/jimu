// Package http serves the order RPCs.
package http

import "example.com/svc/gen/orderv1connect"

// Handler serves OrderService.
type Handler struct{}

// Place places an order.
func (h *Handler) Place() error { return nil }

// NewHandler creates the handler.
func NewHandler() *Handler { return &Handler{} }

var _ orderv1connect.OrderServiceHandler = (*Handler)(nil)

// Admin serves AdminService.
type Admin struct{}

// Purge purges orders.
func (a *Admin) Purge() error { return nil }

// NewAdmin creates the admin handler.
func NewAdmin() *Admin { return &Admin{} }

// Clock is a plain dependency the handlers share.
type Clock struct{}

// NewClock creates the clock.
func NewClock() *Clock { return &Clock{} }

// NewOrderClient provides the generated client of another service.
func NewOrderClient() orderv1connect.OrderServiceClient { return nil }

// Package connectrpc serves the order RPCs.
package connectrpc

// OrderServiceHandler is the generated service interface.
type OrderServiceHandler interface {
	Place() error
}

// Handler serves OrderService.
type Handler struct{}

// Place places an order.
func (h *Handler) Place() error { return nil }

var _ OrderServiceHandler = (*Handler)(nil)

// NewHandler creates the handler.
func NewHandler() OrderServiceHandler { return &Handler{} }

// RegisterOrderServiceHandler mounts the handler.
func RegisterOrderServiceHandler(h OrderServiceHandler) {}

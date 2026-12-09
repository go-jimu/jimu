// Package orderv1connect stands in for generated connect code.
package orderv1connect

// OrderServiceHandler is the generated service interface.
type OrderServiceHandler interface {
	Place() error
}

// AdminServiceHandler is another generated service interface.
type AdminServiceHandler interface {
	Purge() error
}

// RegisterOrderServiceHandler mounts the handler.
func RegisterOrderServiceHandler(h OrderServiceHandler) {}

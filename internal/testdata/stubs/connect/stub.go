// Package connect is a stub for jimu lint fixtures.
package connect

import "context"

// Stub keeps the package non-empty.
const Stub = 1

// ServerFunc mirrors the connect type.
type ServerFunc func(ctx context.Context) error

// ServerInterceptor mirrors the connect type.
type ServerInterceptor func(next ServerFunc) ServerFunc

// Server mirrors the connect type.
type Server struct{}

// NewServer mirrors the connect function.
func NewServer(interceptors ...ServerInterceptor) *Server { return &Server{} }

// Package otelconnect is a stub for jimu lint fixtures.
package otelconnect

import "connectrpc.com/connect/v2"

// Option mirrors the otelconnect type.
type Option func()

// NewServerInterceptor mirrors the otelconnect function.
func NewServerInterceptor(options ...Option) (connect.ServerInterceptor, error) { return nil, nil }

// Package connectrpc runs the RPC server.
package connectrpc

import (
	"net/http"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/otelconnect"
)

func carrier() connect.ServerInterceptor { return nil }

// NewServers builds the servers.
func NewServers() (*http.Server, *http.Server, error) {
	tracing, err := otelconnect.NewServerInterceptor()
	if err != nil {
		return nil, nil, err
	}
	connect.NewServer(tracing, carrier()) // allowed
	connect.NewServer(carrier(), tracing) // want `the otelconnect interceptor runs inside carrier\(\)`
	hardened := &http.Server{             // allowed
		ReadHeaderTimeout: 3 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 * 1024,
	}
	open := &http.Server{ReadHeaderTimeout: time.Second} // want `http.Server leaves IdleTimeout, MaxHeaderBytes unset`
	return hardened, open, nil
}

package domain

import (
	"log/slog" // allowed: the values of log/slog
	"net/http" // allowed: the values of net/http
)

// Route decides where a request goes by its headers.
func Route(h http.Header, method string) int {
	if method == http.MethodGet && h.Get("X-Tenant") != "" {
		return http.StatusOK
	}
	return http.StatusForbidden
}

// Secret prints itself redacted.
type Secret struct{ raw string }

// LogValue prints the secret redacted.
func (Secret) LogValue() slog.Value { return slog.StringValue("[redacted]") }

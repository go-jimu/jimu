// Package secret holds values that print redacted.
package secret

import "log/slog"

// Value is a secret.
type Value struct{ raw string }

// LogValue prints the secret redacted.
func (Value) LogValue() slog.Value { return slog.StringValue("[redacted]") }

var _ slog.LogValuer = Value{}

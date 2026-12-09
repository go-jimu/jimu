// Package logging is a stub for jimu lint fixtures.
package logging

import "log/slog"

// Stub keeps the package non-empty.
const Stub = 1

// Error mirrors the components function.
func Error(err error) slog.Attr { return slog.Any("error", err) }

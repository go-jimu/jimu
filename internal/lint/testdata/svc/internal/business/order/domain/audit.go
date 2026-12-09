//go:build integration

package domain

import "log/slog"

// Audit logs from domain, loaded only with the integration tag.
func Audit() { slog.Info("audit") }

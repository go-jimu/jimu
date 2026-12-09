// Package application holds the user use cases.
package application

import (
	"context"
	"log/slog"

	"github.com/samber/oops"
)

// Register logs a registration.
func Register(ctx context.Context, logger *slog.Logger, userID, email, token string) error {
	logger.InfoContext(ctx, "registered", "user_id", userID, slog.String("page_token", token)) // allowed
	logger.InfoContext(ctx, "registered", "email", email)                                      // want `log or error context key email names sensitive data`
	slog.Info("registered", slog.String("access_token", token))                                // want `log or error context key access_token names sensitive data`
	return oops.With("user_id", userID, "Password", token).Errorf("rejected")                  // want `log or error context key Password names sensitive data`
}

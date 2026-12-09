package infrastructure

import (
	"context"
	"errors"
	"log"
	"log/slog"

	"github.com/go-jimu/components/logging"
)

var errLate = errors.New("late")

func deliver(ctx context.Context, logger *slog.Logger, err error) {
	logger.Info("delivered")                                                               // want `internal/business/order/infrastructure calls slog\.Logger\.Info with ctx in scope\. Log calls pass the request context`
	slog.Warn("late")                                                                      // want `calls slog\.Warn with ctx in scope`
	logging.FromContext(ctx).InfoContext(ctx, "delivered", slog.String("order_id", "o-1")) // allowed
	logger.ErrorContext(ctx, "delivery failed", logging.Error(err))                        // allowed
	logger.ErrorContext(ctx, "delivery failed", "error", err)                              // want `logs an error as a plain attribute\. Errors are logged through logging\.Error\(err\)`
	logger.ErrorContext(ctx, "delivery failed", slog.Any("error", errLate))                // want `logs an error as a plain attribute`
	logger.WarnContext(ctx, "slow", "orderID", "o-1")                                      // want `logs the key "orderID"\. Log attribute keys are snake_case.*Rename the key to "order_id"`
	logger.LogAttrs(ctx, slog.LevelInfo, "delivered", slog.Int("retry-count", 1))          // want `logs the key "retry-count"`
	go func() {
		logger.Info("background") // want `calls slog\.Logger\.Info with ctx in scope`
	}()
	log.Printf("delivered %v", err) // want `calls log\.Printf\. Services log through log/slog`
}

func startup(logger *slog.Logger) {
	logger.Info("starting", slog.String("component", "delivery")) // allowed: no ctx in scope
}

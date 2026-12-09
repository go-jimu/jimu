package http

import (
	"context"
	"errors"

	"github.com/go-jimu/components/transaction"
)

func status(err error) int {
	if errors.Is(err, transaction.ErrOutcomeUnknown) { // allowed: transport maps the outcome to a protocol code
		return 503
	}
	return 500
}

func detached(ctx context.Context) context.Context {
	return transaction.Detach(ctx) // want `internal/business/order/transport/http calls transaction\.Detach\. Transport or domain takes part in the transaction`
}

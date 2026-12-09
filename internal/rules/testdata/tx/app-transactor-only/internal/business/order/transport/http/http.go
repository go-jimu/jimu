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
	return transaction.Detach(ctx) // want `internal/business/order/transport/http calls transaction\.Detach\. Transport takes part in the transaction`
}

// Handler holds a Transactor; ddd/transport-thin-adapter reports it once, at the field.
type Handler struct {
	tx transaction.Transactor // allowed: ddd/transport-thin-adapter reports the Transactor
}

func (h *Handler) run(ctx context.Context, fn func(context.Context) error) error {
	return h.tx.Within(ctx, fn) // allowed: ddd/transport-thin-adapter reports the Transactor
}

package domain

import (
	"context"

	"github.com/go-jimu/components/transaction"
)

func detached(ctx context.Context) context.Context {
	return transaction.Detach(ctx) // want `internal/business/order/domain calls transaction\.Detach`
}

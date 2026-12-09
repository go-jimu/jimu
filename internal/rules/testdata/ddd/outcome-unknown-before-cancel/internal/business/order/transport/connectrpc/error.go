// Package connectrpc serves the order RPCs.
package connectrpc

import (
	"context"
	"errors"

	"github.com/go-jimu/components/transaction"
)

// Code is a protocol status.
type Code int

func mapError(err error) Code {
	switch {
	case errors.Is(err, transaction.ErrOutcomeUnknown):
		return 2
	case errors.Is(err, context.Canceled): // allowed
		return 1
	}
	return 13
}

func mapErrorLate(err error) Code {
	switch {
	case errors.Is(err, context.DeadlineExceeded): // want `mapErrorLate matches context.DeadlineExceeded before transaction.ErrOutcomeUnknown`
		return 4
	case errors.Is(err, transaction.ErrOutcomeUnknown):
		return 2
	}
	return 13
}

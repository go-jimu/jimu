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

func mapErrorSwitch(err error) Code {
	switch err {
	case context.Canceled: // want `mapErrorSwitch matches context.Canceled before transaction.ErrOutcomeUnknown`
		return 1
	case transaction.ErrOutcomeUnknown:
		return 2
	}
	return 13
}

// Updates is a server stream of order updates.
type Updates interface {
	Send(update string) error
}

func streamUpdates(next func() (string, error), out Updates) error {
	for {
		update, err := next()
		if errors.Is(err, context.Canceled) { // allowed: the stream ends with its client and maps no commit
			return nil
		}
		if err != nil {
			return err
		}
		if err := out.Send(update); err != nil {
			return err
		}
	}
}

func mapErrorObserved(err error, observe func(func(error) bool)) Code {
	observe(func(err error) bool {
		return errors.Is(err, context.Canceled) // allowed: the func literal runs where observe calls it
	})
	if errors.Is(err, transaction.ErrOutcomeUnknown) {
		return 2
	}
	return 13
}

// Package infrastructure stores orders.
package infrastructure

import (
	"github.com/go-jimu/components/fsm"

	"example.com/svc/internal/business/order/domain"
)

// Extend adds a transition.
func Extend(sm fsm.StateMachine) error {
	return sm.AddTransition(domain.StatePaid, domain.StatePending, "refund", nil) // want `infrastructure defines state machine transitions`
}

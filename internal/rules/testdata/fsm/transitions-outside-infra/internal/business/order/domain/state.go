// Package domain is the order model.
package domain

import "github.com/go-jimu/components/fsm"

const (
	// StatePending is a pending order.
	StatePending fsm.StateLabel = "order.pending"
	// StatePaid is a paid order.
	StatePaid fsm.StateLabel = "order.paid"
)

var orderMachine = fsm.MustFreeze(newOrderMachine())

func newOrderMachine() fsm.StateMachine {
	sm := fsm.NewStateMachine("order")
	_ = sm.AddTransition(StatePending, StatePaid, "pay", nil) // allowed
	return sm
}

// Machine returns the order state machine.
func Machine() fsm.RuntimeStateMachine {
	return orderMachine
}

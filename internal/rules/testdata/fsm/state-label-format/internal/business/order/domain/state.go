// Package domain is the order model.
package domain

import "github.com/go-jimu/components/fsm"

const (
	// StatePending is a pending order.
	StatePending fsm.StateLabel = "order.pending" // allowed
	// StatePaid is a paid order.
	StatePaid fsm.StateLabel = "paid" // want `state label "paid" lacks its aggregate prefix`
	// StateRefunded is a refunded order.
	StateRefunded fsm.StateLabel = "Order.Refunded" // want `state label "Order.Refunded" lacks its aggregate prefix`
)

var orderMachine = fsm.MustFreeze(newOrderMachine())

func newOrderMachine() fsm.StateMachine {
	sm := fsm.NewStateMachine("order")
	_ = sm.AddTransition(StatePending, StatePaid, "pay", nil)
	_ = sm.AddTransition(StatePaid, StateRefunded, "refund", nil)
	return sm
}

// Machine returns the order state machine.
func Machine() fsm.RuntimeStateMachine {
	return orderMachine
}

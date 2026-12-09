// Package domain is the order model.
package domain

import "github.com/go-jimu/components/fsm"

const (
	// StatePending is a pending order.
	StatePending fsm.StateLabel = "order.pending" // allowed
	// StatePaid is a paid order.
	StatePaid fsm.StateLabel = "paid" // want `state label "paid" lacks its aggregate prefix`
)

var orderMachine = fsm.MustFreeze(newOrderMachine()) // allowed

func newOrderMachine() fsm.StateMachine {
	sm := fsm.NewStateMachine("order")
	_ = sm.AddTransition(StatePending, StatePaid, "pay", nil)
	return sm
}

// Machine returns a machine frozen on demand.
func Machine() fsm.RuntimeStateMachine {
	_ = orderMachine
	return fsm.MustFreeze(newOrderMachine()) // want `fsm.MustFreeze runs inside a function`
}

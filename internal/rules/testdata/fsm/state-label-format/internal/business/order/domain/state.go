// Package domain is the order model.
package domain

import "github.com/go-jimu/components/fsm"

const (
	// StatePending is a pending order.
	StatePending fsm.StateLabel = "order.pending" // allowed
	// StatePaid is a paid order.
	StatePaid fsm.StateLabel = "paid" // want `state label "paid" lacks its aggregate prefix`
	// StateRefunded is a refunded order.
	StateRefunded fsm.StateLabel = "Order.Refunded" // want `state label "Order.Refunded" departs from lowercase snake_case.*Rename the label to order\.refunded`
	// StatePartlyPaid is a partly paid order.
	StatePartlyPaid fsm.StateLabel = "order.PartlyPaid" // want `state label "order.PartlyPaid" departs from lowercase snake_case.*Rename the label to order\.partly_paid`
)

const (
	// StatusShipped is a shipped order, an untyped constant used as a label.
	StatusShipped = "shipped" // want `state label "shipped" lacks its aggregate prefix`
	// StatusClosed is a closed order, an untyped constant used as a label.
	StatusClosed = "order.closed" // allowed
	// StatusArchived is an archived order, a string constant converted to a label.
	StatusArchived string = "Archived"
	// StatusReady is a ready order, used as a plain string.
	StatusReady = "ready" // allowed: never becomes a label
)

var orderMachine = fsm.MustFreeze(newOrderMachine())

func newOrderMachine() fsm.StateMachine {
	sm := fsm.NewStateMachine("order")
	_ = sm.AddTransition(StatePending, StatePaid, "pay", nil)
	_ = sm.AddTransition(StatePaid, StateRefunded, "refund", nil)
	_ = sm.AddTransition(StatePaid, StatusShipped, "ship", nil)
	_ = sm.RegisterStateBuilder(StatusShipped, func() fsm.State { return fsm.NewSimpleState(StatusShipped) })
	_ = sm.RegisterStateBuilder(StatusClosed, func() fsm.State { return fsm.NewSimpleState(StatusClosed) })
	_ = sm.RegisterStateBuilder(fsm.StateLabel(StatusArchived), nil) // want `state label "Archived" lacks its aggregate prefix`
	_ = sm.RegisterStateBuilder("order.draft", nil)                  // allowed
	return sm
}

// Machine returns the order state machine.
func Machine() fsm.RuntimeStateMachine {
	return orderMachine
}

// Ready names the ready status.
func Ready() string {
	return StatusReady
}

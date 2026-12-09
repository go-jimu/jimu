// Package fsm is a stub for jimu lint fixtures.
package fsm

// Stub keeps the package non-empty.
const Stub = 1

// StateLabel mirrors the components type.
type StateLabel string

// Action mirrors the components type.
type Action string

// State mirrors the components interface.
type State interface {
	Label() StateLabel
}

// StateContext mirrors the components interface.
type StateContext interface {
	CurrentState() State
	SetState(next State) error
}

// Condition mirrors the components type.
type Condition func(StateContext) bool

// StateBuilder mirrors the components type.
type StateBuilder func() State

// RuntimeStateMachine mirrors the components interface.
type RuntimeStateMachine interface {
	Name() string
	HasTransition(StateLabel, Action) bool
}

// StateMachine mirrors the components interface.
type StateMachine interface {
	RuntimeStateMachine
	AddTransition(StateLabel, StateLabel, Action, Condition) error
	RegisterStateBuilder(StateLabel, StateBuilder) error
	Freeze() (RuntimeStateMachine, error)
}

// NewStateMachine mirrors the components function.
func NewStateMachine(name string) StateMachine { return nil }

// MustFreeze mirrors the components function.
func MustFreeze(sm StateMachine) RuntimeStateMachine { return sm }

// SimpleState mirrors the components type.
type SimpleState struct{ label StateLabel }

// NewSimpleState mirrors the components function.
func NewSimpleState(label StateLabel) *SimpleState { return &SimpleState{label: label} }

// Label returns the state's label.
func (s *SimpleState) Label() StateLabel { return s.label }

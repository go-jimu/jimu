# State machines are frozen package values

An aggregate's state machine is defined in domain, next to the aggregate,
and frozen once with `fsm.MustFreeze` in a package-level variable. Its
state labels read `<aggregate>.<state>` in lower snake case, such as
`order.paid`. The machine is then checked when the package loads, shared by
every use case, and its labels stay unique across aggregates.

## Example

```go
const (
	StatePending fsm.StateLabel = "order.pending"
	StatePaid    fsm.StateLabel = "order.paid"
)

var orderMachine = fsm.MustFreeze(newOrderMachine())

func newOrderMachine() fsm.StateMachine {
	sm := fsm.NewStateMachine("order")
	_ = sm.AddTransition(StatePending, StatePaid, "pay", nil)
	return sm
}
```

## Moving existing code

- `MustFreeze` inside a function: move it into a package-level `var`.
- A label without its aggregate prefix: rename it to
  `<aggregate>.<state>`; stored states need a data migration.
- Transitions added in infrastructure: move the definition into domain.

package domain

// Order is the aggregate.
type Order struct {
	ID string `validate:"required,uuid"` // allowed
}

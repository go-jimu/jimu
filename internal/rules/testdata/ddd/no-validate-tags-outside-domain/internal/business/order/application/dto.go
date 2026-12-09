package application

// PlaceOrder is the command.
type PlaceOrder struct {
	Email string `validate:"required,email"` // want `internal/business/order/application field PlaceOrder\.Email has a validate tag\. A business invariant sits on a type outside the domain`
	Note  string // allowed
}

package application

// PlaceOrder is the command.
type PlaceOrder struct {
	Email string `validate:"required,email"` // want `internal/business/order/application field PlaceOrder\.Email has a validate tag\. Business invariants are validate tags on domain types`
	Note  string // allowed
}

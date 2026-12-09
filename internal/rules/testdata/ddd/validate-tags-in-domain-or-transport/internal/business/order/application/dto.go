package application

// PlaceOrder is the command.
type PlaceOrder struct {
	Email string `validate:"required,email"` // want `internal/business/order/application field PlaceOrder\.Email has a validate tag\. A constraint sits on an application or infrastructure type`
	Note  string // allowed
	Lines []struct {
		SKU string `validate:"required"` // want `field PlaceOrder\.Lines\.SKU has a validate tag`
	}
}

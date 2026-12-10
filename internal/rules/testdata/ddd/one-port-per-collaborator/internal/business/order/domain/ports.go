package domain

import "context"

// Payments authorizes order payments.
type Payments interface { // global `^Port domain\.Payments shares the billing context with domain\.Refunds\. .*Merge domain\.Payments and domain\.Refunds into one Domain-owned Port named after the collaborator`
	Authorize(ctx context.Context, orderID string) error
}

// Refunds refunds order payments.
type Refunds interface { // global `^Port domain\.Refunds shares the billing context with domain\.Payments\. `
	Refund(ctx context.Context, orderID string) error
}

// Stock reserves the order's items.
type Stock interface { // global `^Port domain\.Stock shares the stock context with domain\.Catalog\. `
	Reserve(ctx context.Context, orderID string) error
}

// Catalog reads the stock context's public contract, a second Port to the context Stock reaches.
type Catalog interface { // global `^Port domain\.Catalog shares the stock context with domain\.Stock\. `
	Describe(ctx context.Context, sku string) error
}

// Notifier tells the customer about the order.
type Notifier interface { // allowed: adapters reaching only net/http are not judged
	Notify(ctx context.Context, orderID string) error
}

// Mailer mails the customer.
type Mailer interface { // allowed: adapters reaching only net/http are not judged
	Mail(ctx context.Context, orderID string) error
}

// OrderRepository stores orders.
type OrderRepository interface { // allowed: persistence is no collaborator
	Save(ctx context.Context, orderID string) error
}

// ShipmentRepository stores shipments.
type ShipmentRepository interface { // allowed: persistence is no collaborator
	SaveShipment(ctx context.Context, orderID string) error
}

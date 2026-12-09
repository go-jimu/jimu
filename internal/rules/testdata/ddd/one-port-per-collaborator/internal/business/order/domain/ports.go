package domain

import "context"

// Payments authorizes order payments.
type Payments interface { // global `^Port domain\.Payments shares contract billing\.private\.v1 with domain\.Refunds\. .*Merge domain\.Payments and domain\.Refunds into one Domain-owned Port named after the collaborator`
	Authorize(ctx context.Context, orderID string) error
}

// Refunds refunds order payments.
type Refunds interface { // global `^Port domain\.Refunds shares contract billing\.private\.v1 with domain\.Payments\. `
	Refund(ctx context.Context, orderID string) error
}

// Stock reserves the order's items.
type Stock interface { // allowed: one Port per collaborator
	Reserve(ctx context.Context, orderID string) error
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

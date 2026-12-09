package application

import "context"

// BillingPort sends invoices.
type BillingPort interface { // global `^Port application\.BillingPort shares the billing context with application\.LedgerPort\. `
	Invoice(ctx context.Context, orderID string) error
}

// CardPort charges cards.
type CardPort interface { // global `^Port application\.CardPort shares client module example\.com/payclient with application\.WalletPort\. .*one Application Port named after the collaborator`
	Charge(ctx context.Context, orderID string) error
}

// WalletPort debits wallets.
type WalletPort interface { // global `^Port application\.WalletPort shares client module example\.com/payclient with application\.CardPort\. `
	Debit(ctx context.Context, orderID string) error
}

// ShelfPort shelves returned items.
type ShelfPort interface { // allowed: the adapter's Shelve reaches stock alone, though the adapter also holds the billing client
	Shelve(ctx context.Context, orderID string) error
}

// ShelfAuditPort adds an audit to ShelfPort.
type ShelfAuditPort interface { // allowed: a Port that embeds another extends it
	ShelfPort
	Audit(ctx context.Context, orderID string) error
}

// LedgerPort posts ledger entries.
type LedgerPort interface { // global `^Port application\.LedgerPort shares the billing context with application\.BillingPort\. `
	Post(ctx context.Context, orderID string) error
}

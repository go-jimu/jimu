package application

import "context"

// BillingPort sends invoices.
type BillingPort interface { // allowed: a Domain-owned Port and an Application Port may reach one authority
	Invoice(ctx context.Context, orderID string) error
}

// CardPort charges cards.
type CardPort interface { // global `^Port application\.CardPort shares client module example\.com/payclient with application\.WalletPort\. .*one Application Port named after the channel`
	Charge(ctx context.Context, orderID string) error
}

// WalletPort debits wallets.
type WalletPort interface { // global `^Port application\.WalletPort shares client module example\.com/payclient with application\.CardPort\. `
	Debit(ctx context.Context, orderID string) error
}

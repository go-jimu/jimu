package order

import "github.com/go-jimu/components/transaction"

func transactor(m *transaction.Manager) transaction.Transactor { // allowed: the module wires the Manager
	return m
}

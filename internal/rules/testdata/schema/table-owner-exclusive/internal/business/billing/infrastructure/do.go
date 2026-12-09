// Package infrastructure persists invoices.
package infrastructure

type invoiceDO struct {
	ID string `xorm:"'id' pk"`
}

func (*invoiceDO) TableName() string { return "invoice" } // allowed

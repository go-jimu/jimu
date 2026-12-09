// Package infrastructure persists orders.
package infrastructure

type orderDO struct {
	ID string `xorm:"'id' pk"`
}

func (orderDO) TableName() string { return "order" } // allowed

type invoiceDO struct {
	ID string `xorm:"'id' pk"`
}

func (invoiceDO) TableName() string { return "invoice" } // want "invoiceDO.TableName in order maps table invoice, whose -- Owner: is billing"

const countOrders = "SELECT COUNT(*) FROM `order` WHERE id = ?" // allowed

const sumInvoices = `SELECT SUM(amount) FROM invoice WHERE order_id = ?` // want "constant SQL in order names table invoice, whose -- Owner: is billing"

const message = "the invoice from billing" // allowed

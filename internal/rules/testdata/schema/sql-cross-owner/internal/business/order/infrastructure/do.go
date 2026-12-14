// Package infrastructure persists orders.
package infrastructure

import "github.com/huandu/go-sqlbuilder"

type orderDO struct {
	ID string `xorm:"'id' pk"`
}

func (orderDO) TableName() string { return "order" } // allowed

type invoiceDO struct {
	ID string `xorm:"'id' pk"`
}

func (invoiceDO) TableName() string { return "invoice" } // allowed

const orderColumns = "id"

const countOrders = "SELECT COUNT(*) FROM `order` WHERE id = ?" // allowed

const sumInvoices = `SELECT SUM(amount) FROM invoice WHERE order_id = ?` // want "constant SQL in order names table invoice, whose -- Owner: is billing"

const message = "the invoice from billing" // allowed

const quotedInvoices = `SELECT id FROM "invoice" WHERE order_id = $1` // want "constant SQL in order names table invoice"

const quotedOrders = `SELECT id FROM "order" WHERE id = $1` // allowed

func queries(dynamic string) {
	_ = "SELECT " + orderColumns + " FROM order WHERE id = ?" // allowed
	_ = "SELECT " + orderColumns + " FROM invoice WHERE id = ?" // want "constant SQL in order names table invoice, whose -- Owner: is billing"
	_ = "SELECT " + orderColumns + " FROM invoice WHERE " + dynamic // want "constant SQL in order names table invoice, whose -- Owner: is billing"

	sb := sqlbuilder.MySQL.NewSelectBuilder()
	sb.Select("id").From("order") // allowed
	sb.Select("id").From("invoice i") // want "constant SQL in order names table invoice, whose -- Owner: is billing"
	sb.JoinWithOption(sqlbuilder.LeftJoin, "invoice", "invoice.order_id = order.id") // want "constant SQL in order names table invoice, whose -- Owner: is billing"

	st := sqlbuilder.NewStruct(new(orderDO))
	st.SelectFrom("order") // allowed
	st.Update("invoice", orderDO{}) // want "constant SQL in order names table invoice, whose -- Owner: is billing"
	sqlbuilder.DeleteFrom("invoice") // want "constant SQL in order names table invoice, whose -- Owner: is billing"
}

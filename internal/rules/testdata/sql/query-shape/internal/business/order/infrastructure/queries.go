// Package infrastructure stores orders.
package infrastructure

const (
	listOrders   = "SELECT id, status FROM orders WHERE customer_id = ? ORDER BY id LIMIT 50" // allowed
	allOrders    = "SELECT * FROM orders"                                                     // want `the SQL literal uses SELECT \*`
	insertOrder  = "INSERT INTO orders VALUES (?, ?)"                                         // want `the SQL literal uses an INSERT without a column list`
	purgeOrders  = "DELETE FROM orders WHERE status = 'done' LIMIT 100"                       // want `the SQL literal uses an UPDATE or DELETE with LIMIT`
	searchOrders = "SELECT id FROM orders WHERE note LIKE '%gift%'"                           // want `the SQL literal uses a LIKE with a leading wildcard`
)

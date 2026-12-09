// Package infrastructure stores orders.
package infrastructure

// orderDO is the order row.
type orderDO struct {
	ID    string `xorm:"'id' pk"`
	Email string `xorm:"'email'" validate:"email"` // want `internal/business/order/infrastructure field orderDO\.Email has a validate tag`
}

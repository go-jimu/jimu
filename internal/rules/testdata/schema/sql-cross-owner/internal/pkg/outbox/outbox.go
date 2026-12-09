// Package outbox runs the relay.
package outbox

type recordDO struct {
	ID string `xorm:"'id'"`
}

func (recordDO) TableName() string { return "outbox_records" } // allowed

type stolenDO struct {
	ID string `xorm:"'id'"`
}

func (stolenDO) TableName() string { return "order" } // allowed

const purgeOrders = "DELETE FROM `order` WHERE id = ?" // allowed

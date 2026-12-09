// Package outbox runs the relay.
package outbox

type recordDO struct {
	ID string `xorm:"'id'"`
}

func (recordDO) TableName() string { return "outbox_records" } // allowed

type stolenDO struct {
	ID string `xorm:"'id'"`
}

func (stolenDO) TableName() string { return "order" } // want "stolenDO.TableName in outbox maps table order, whose -- Owner: is order"

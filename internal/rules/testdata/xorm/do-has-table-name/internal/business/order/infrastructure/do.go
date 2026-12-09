package infrastructure

type orderDO struct { // allowed
	ID string `xorm:"'id' pk"`
}

// TableName names the table.
func (orderDO) TableName() string { return "order" }

type lineDO struct { // want `internal/business/order/infrastructure data object lineDO lacks a TableName method\. The data object leaves its table to xorm's naming`
	ID string `xorm:"'id' pk"`
}

type view struct { // allowed: no xorm tags
	ID string
}

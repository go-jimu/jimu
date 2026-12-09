package infrastructure

type orderDO struct { // allowed
	ID string `xorm:"'id' pk"`
}

// TableName names the table.
func (orderDO) TableName() string { return "order" }

type lineDO struct { // want `table row infrastructure.lineDO lacks a TableName method\. The table row leaves its table to xorm's naming`
	ID string `xorm:"'id' pk"`
}

type orderSummary struct { // allowed: a query result shape names no table
	ID    string `xorm:"'id'"`
	Lines int    `xorm:"'lines'"`
}

type view struct { // allowed: no xorm tags
	ID string
}

package application

type orderRow struct { // want `internal/business/order/application declares xorm data object orderRow\. A persistence model sits outside the adapter`
	ID string `xorm:"'id' pk"`
}

// TableName names the table.
func (*orderRow) TableName() string { return "order" }

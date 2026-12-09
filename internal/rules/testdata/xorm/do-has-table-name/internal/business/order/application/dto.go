package application

type orderRow struct { // want `internal/business/order/application declares xorm data object orderRow\. Data objects with xorm tags live`
	ID string `xorm:"'id' pk"`
}

// TableName names the table.
func (*orderRow) TableName() string { return "order" }

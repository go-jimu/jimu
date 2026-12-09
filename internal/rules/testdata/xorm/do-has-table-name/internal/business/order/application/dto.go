package application

// OrderRow is a table row declared outside infrastructure.
type OrderRow struct { // allowed: reported where xorm takes it
	ID string `xorm:"'id' pk"`
}

// TableName names the table.
func (*OrderRow) TableName() string { return "order" }

package infrastructure

type orderDO struct {
	ID        string `xorm:"id pk"`            // want `internal/business/order/infrastructure field orderDO\.ID has xorm tag "id pk"\. An xorm tag is '-'.*write xorm:"'id' pk"`
	Name      string `xorm:"name" json:"name"` // want `field orderDO\.Name has xorm tag "name"`
	Version   int    `xorm:"version"`          // want `field orderDO\.Version has xorm tag "version".*quote the column name and move the behaviour`
	CreatedAt int64  `xorm:"'created_at'"`     // allowed
	Status    int    `xorm:"'status' pk"`      // allowed
	Note      string `xorm:"-"`                // allowed
}

// TableName names the table.
func (orderDO) TableName() string { return "order" }

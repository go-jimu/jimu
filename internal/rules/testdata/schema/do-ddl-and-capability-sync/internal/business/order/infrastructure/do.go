// Package infrastructure persists orders.
package infrastructure

type orderDO struct {
	ID          string `xorm:"'id' pk"`                                 // allowed
	TotalCents  int64  `xorm:"total_cents"`                             // allowed
	Version     int    `xorm:"'version'"`                               // allowed
	Note        string `xorm:"'note'"`                                  // want "orderDO maps column note, which table order lacks"
	Ignored     string `xorm:"-"`                                       // allowed
	Revision    int    `xorm:"version int unsigned notnull default(1)"` // want "orderDO maps column revision, which table order lacks"
	TotalCents2 int64  `xorm:"bigint notnull"`                          // want "orderDO maps column total_cents2, which table order lacks"
	PlacedAt    int64  `xorm:"notnull created"`                         // want "orderDO maps column placed_at, which table order lacks"
}

func (orderDO) TableName() string { return "order" }

type lineDO struct {
	ID string `xorm:"'id' pk"`
}

func (lineDO) TableName() string { return "order_lines" } // want "lineDO maps table order_lines, which no schema.sql creates"

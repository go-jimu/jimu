package infrastructure

import (
	"xorm.io/xorm"

	"example.com/svc/internal/business/order/application"
)

func save(s *xorm.Session, id string) error {
	if _, err := s.Insert(&orderDO{ID: id}); err != nil {
		return err
	}
	if _, err := s.Insert(&lineDO{ID: id}); err != nil {
		return err
	}
	_, err := s.Insert(&application.OrderRow{ID: id}) // want `xorm Insert takes application.OrderRow, a table row declared outside infrastructure`
	return err
}

func load(s *xorm.Session, id string) (*orderDO, []orderSummary, error) {
	row := &orderDO{}
	if _, err := s.ID(id).Get(row); err != nil {
		return nil, nil, err
	}
	summary := &orderSummary{}
	if _, err := s.SQL("SELECT id, COUNT(*) AS lines FROM order_line GROUP BY id").Get(summary); err != nil { // allowed: a query result
		return nil, nil, err
	}
	var all []orderSummary
	return row, all, s.Find(&all)
}

var _ = view{}

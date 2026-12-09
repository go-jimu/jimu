package mysqltest

import "xorm.io/xorm"

// Tables creates the tables for a test.
func Tables(engine *xorm.Engine, beans ...any) error {
	return engine.Sync2(beans...) // allowed: test support package
}

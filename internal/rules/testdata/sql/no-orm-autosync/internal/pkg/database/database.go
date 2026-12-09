package database

import "xorm.io/xorm"

// Prepare readies the engine.
func Prepare(engine *xorm.Engine, beans ...any) error {
	if err := engine.Sync(beans...); err != nil { // want `internal/pkg/database calls xorm\.Engine\.Sync\. ORM sync alters the database`
		return err
	}
	if err := engine.Sync2(beans...); err != nil { // want `calls xorm\.Engine\.Sync2`
		return err
	}
	if err := engine.CreateTables(beans...); err != nil { // want `calls xorm\.Engine\.CreateTables`
		return err
	}
	session := engine.NewSession()       // allowed
	return session.CreateTable(beans[0]) // want `calls xorm\.Session\.CreateTable`
}

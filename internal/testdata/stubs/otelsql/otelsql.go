package otelsql

import (
	"database/sql"
	"database/sql/driver"
)

func Open(string, string, ...any) (*sql.DB, error) { return nil, nil }
func OpenDB(driver.Connector, ...any) *sql.DB      { return nil }

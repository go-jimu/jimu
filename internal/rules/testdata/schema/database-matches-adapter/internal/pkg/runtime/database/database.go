// Package database opens the service's PostgreSQL database.
package database

import jimupgx "github.com/go-jimu/contrib/transaction/pgx"

// DB is the database repositories run their statements on.
type DB = jimupgx.DB

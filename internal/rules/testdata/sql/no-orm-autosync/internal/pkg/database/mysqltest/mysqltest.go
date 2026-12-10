package mysqltest

import (
	"context"

	outboxpgx "github.com/go-jimu/contrib/event/outbox/pgx"
	"xorm.io/xorm"
)

// Tables creates the tables for a test.
func Tables(engine *xorm.Engine, beans ...any) error {
	return engine.Sync2(beans...) // allowed: test support package
}

// StoreTable creates a store's table for a test.
func StoreTable(ctx context.Context, store *outboxpgx.Store) error {
	return store.CreateTable(ctx) // allowed: test support package
}

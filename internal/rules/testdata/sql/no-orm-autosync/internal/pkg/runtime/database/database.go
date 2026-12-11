package database

import (
	"context"

	outboxpgx "github.com/go-jimu/contrib/event/outbox/pgx"
	idempotencyxorm "github.com/go-jimu/contrib/idempotency/xorm"
	"xorm.io/xorm"
)

// Prepare readies the engine.
func Prepare(engine *xorm.Engine, beans ...any) error {
	if err := engine.Sync(beans...); err != nil { // want `internal/pkg/runtime/database calls xorm\.Engine\.Sync\. ORM sync alters the database`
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

// PrepareStores readies the stores' tables.
func PrepareStores(ctx context.Context, outbox *outboxpgx.Store, idempotency *idempotencyxorm.Store) error {
	if err := outbox.CreateTable(ctx); err != nil { // want `calls outboxpgx\.Store\.CreateTable\. The store creates its table outside schema\.sql`
		return err
	}
	return idempotency.CreateTable(ctx) // want `calls idempotencyxorm\.Store\.CreateTable`
}

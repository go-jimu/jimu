package infrastructure

import (
	"database/sql"

	jimuxorm "github.com/go-jimu/contrib/transaction/xorm"
	"github.com/jackc/pgx/v5/pgxpool"
	"xorm.io/xorm"
)

type orderRepository struct {
	engine *xorm.Engine // want `internal/business/order/infrastructure uses xorm\.Engine\. Business code reaches the database through the transaction-aware`
	db     *jimuxorm.DB // allowed
}

type legacyStore struct {
	pool *pgxpool.Pool // want `uses pgxpool\.Pool`
	raw  *sql.DB       // want `uses sql\.DB`
}

var errNotFound = sql.ErrNoRows // allowed: a sentinel error is a value, not a database handle

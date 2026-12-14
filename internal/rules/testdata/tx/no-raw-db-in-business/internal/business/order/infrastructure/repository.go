package infrastructure

import (
	"context"
	"database/sql"

	"github.com/XSAM/otelsql"
	jimupgx "github.com/go-jimu/contrib/transaction/pgx"
	jimuxorm "github.com/go-jimu/contrib/transaction/xorm"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"xorm.io/xorm"
)

type orderRepository struct {
	engine *xorm.Engine // want `internal/business/order/infrastructure uses xorm\.Engine\. Statements on this handle run on the connection pool`
	db     *jimuxorm.DB // allowed
}

type legacyStore struct {
	pool *pgxpool.Pool // want `uses pgxpool\.Pool`
	raw  *sql.DB       // want `uses sql\.DB`
	conn *sql.Conn     // want `uses sql\.Conn`
	tx   *sql.Tx       // want `uses sql\.Tx`
}

type pgStore struct {
	conn *pgx.Conn   // want `uses pgx\.Conn`
	db   *jimupgx.DB // allowed
}

func dial(ctx context.Context) (*pgx.Conn, error) { // want `uses pgx\.Conn`
	_, _ = sql.Open("mysql", "")    // want `calls sql\.Open`
	_, _ = otelsql.Open("mysql", "") // want `calls otelsql\.Open`
	return pgx.Connect(ctx, "postgres://localhost") // want `calls pgx\.Connect`
}

var errNotFound = sql.ErrNoRows // allowed: a sentinel error is a value, not a database handle

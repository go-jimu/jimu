package database

import (
	jimuxorm "github.com/go-jimu/contrib/transaction/xorm"
	"xorm.io/xorm"
)

// NewDB wraps the engine.
func NewDB(engine *xorm.Engine) *jimuxorm.DB { // allowed: internal/jimu/database owns the engine
	return &jimuxorm.DB{}
}

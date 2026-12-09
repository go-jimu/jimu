package database

import (
	"testing"

	"xorm.io/xorm"
)

func TestPrepare(t *testing.T) {
	engine := &xorm.Engine{}
	_ = engine.Sync2(struct{}{}) // allowed: tests may build throwaway tables
}

package infrastructure

import (
	"testing"

	"xorm.io/xorm"
)

func newEngine(t *testing.T) *xorm.Engine { // allowed: tests open their own engine
	t.Helper()
	return &xorm.Engine{} // allowed
}

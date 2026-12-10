// Package storetest starts the stores and the graph that tests run against.
package storetest

import (
	_ "github.com/go-sql-driver/mysql" // allowed: a test support package opens what the test needs
	_ "go.uber.org/fx"                 // allowed
	_ "xorm.io/xorm"                   // allowed
)

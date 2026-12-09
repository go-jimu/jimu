package application

import (
	_ "example.com/svc/internal/pkg/database/mysqltest"           // want "move the code that needs the test support package into a _test.go file"
	_ "github.com/go-jimu/components/transaction"                 // allowed
	_ "github.com/go-jimu/components/transaction/transactiontest" // want "imports test support package github.com/go-jimu/components/transaction/transactiontest. Test support packages serve _test.go files"
)

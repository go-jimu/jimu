package application_test

import (
	_ "example.com/svc/internal/pkg/database/mysqltest"           // allowed
	_ "github.com/go-jimu/components/transaction/transactiontest" // allowed
)

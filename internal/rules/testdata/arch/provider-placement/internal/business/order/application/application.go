package application

import (
	_ "connectrpc.com/connect/v2"      // want "Serve the contract from a handler in transport, or call it"
	_ "github.com/go-sql-driver/mysql" // want "A database driver registers itself outside internal/jimu/database"
	_ "go.uber.org/fx"                 // want "Keep the constructor a plain function"
)

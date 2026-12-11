package main

import (
	_ "connectrpc.com/connect/v2"      // allowed
	_ "github.com/go-sql-driver/mysql" // want "A database driver registers itself outside internal/pkg/runtime/database"
	_ "go.uber.org/fx"                 // allowed
)

func main() {}

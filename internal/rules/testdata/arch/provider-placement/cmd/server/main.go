package main

import (
	_ "connectrpc.com/connect/v2"      // allowed
	_ "github.com/go-sql-driver/mysql" // want "Data access happens outside a repository"
	_ "go.uber.org/fx"                 // allowed
)

func main() {}

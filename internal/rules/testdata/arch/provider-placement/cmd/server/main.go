package main

import (
	_ "connectrpc.com/connect/v2"      // allowed
	_ "github.com/go-sql-driver/mysql" // want "Database drivers and ORMs live in infrastructure"
	_ "go.uber.org/fx"                 // allowed
)

func main() {}

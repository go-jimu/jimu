package main

import (
	_ "example.com/svc/internal/business/order"             // allowed
	_ "example.com/svc/internal/business/order/application" // want "Entry points import context modules"
	_ "example.com/svc/internal/pkg/database"               // allowed
)

func main() {}

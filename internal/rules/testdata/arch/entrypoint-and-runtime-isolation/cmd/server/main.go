package main

import (
	_ "example.com/svc/internal/business/order"             // allowed
	_ "example.com/svc/internal/business/order/application" // want "The entry point reaches inside a context"
	_ "example.com/svc/internal/jimu/database"               // allowed
)

func main() {}

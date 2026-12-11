// Command server runs the service.
package main

import (
	_ "example.com/artifacts/internal/business/order"
	_ "example.com/artifacts/internal/jimu/outbox"
	_ "example.com/idl"
)

func main() {}

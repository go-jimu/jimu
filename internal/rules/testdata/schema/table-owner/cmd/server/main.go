// Command server runs the service.
package main

import (
	_ "example.com/svc/internal/business/order"
	_ "example.com/svc/internal/jimu/outbox"
)

func main() {}

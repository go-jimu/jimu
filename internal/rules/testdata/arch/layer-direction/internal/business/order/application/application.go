package application

import (
	_ "example.com/svc/internal/business/order/application/query" // allowed
	_ "example.com/svc/internal/business/order/domain"            // allowed
	_ "example.com/svc/internal/business/order/infrastructure"    // want "Application depends on domain and on ports it declares"
	_ "example.com/svc/internal/pkg/database"                     // want "Application depends on domain and go-jimu component contracts"
)

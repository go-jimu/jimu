package application

import (
	_ "example.com/svc/internal/pkg/clock"  // allowed: application imports a shared component
	_ "example.com/svc/internal/pkg/render" // global `^internal/business/order/application imports internal/pkg/render, which imports internal/pkg/httpx, which imports net/http and uses http.DefaultClient\. The use case calls another system over HTTP itself`
)

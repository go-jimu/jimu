package application

import (
	"go.opentelemetry.io/otel/trace" // want `internal/business/order/application imports go.opentelemetry.io/otel/trace`
)

var _ trace.Tracer

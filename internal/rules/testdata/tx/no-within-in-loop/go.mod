module example.com/svc

go 1.26.0

require (
	connectrpc.com/connect/v2 v2.0.0
	connectrpc.com/otelconnect v0.0.0
	github.com/go-jimu/components v1.0.0
	github.com/samber/oops v0.0.0
	go.uber.org/fx v0.0.0
)

replace (
	connectrpc.com/connect/v2 => ../../../../testdata/stubs/connect
	connectrpc.com/otelconnect => ../../../../testdata/stubs/otelconnect
	github.com/go-jimu/components => ../../../../testdata/stubs/components
	github.com/samber/oops => ../../../../testdata/stubs/oops
	go.uber.org/fx => ../../../../testdata/stubs/fx
)

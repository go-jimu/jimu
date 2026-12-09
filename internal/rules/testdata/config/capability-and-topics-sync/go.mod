module example.com/svc

go 1.26.0

require (
	github.com/go-jimu/components v1.0.0
	go.uber.org/fx v0.0.0
)

replace (
	github.com/go-jimu/components => ../../../../testdata/stubs/components
	go.uber.org/fx => ../../../../testdata/stubs/fx
)

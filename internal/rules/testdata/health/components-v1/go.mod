module example.com/svc

go 1.26.0

require (
	github.com/go-jimu/components v0.12.14 // want "go.mod requires github.com/go-jimu/components v0.12.14\\. The rules read the components v1 package layout"
	github.com/google/uuid v0.0.0 // allowed
	go.uber.org/fx v0.0.0
)

replace (
	github.com/go-jimu/components => ../../../../testdata/stubs/components
	github.com/google/uuid => ../../../../testdata/stubs/uuid
	go.uber.org/fx => ../../../../testdata/stubs/fx
)

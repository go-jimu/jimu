module example.com/svc

go 1.26.0

require (
	example.com/payclient v0.0.0
	github.com/go-jimu/contrib v0.0.0
	github.com/google/uuid v0.0.0
)

replace (
	example.com/payclient => ../../../../testdata/stubs/payclient
	github.com/go-jimu/contrib => ../../../../testdata/stubs/contrib
	github.com/google/uuid => ../../../../testdata/stubs/uuid
)

module example.com/svc

go 1.26.0

require (
	github.com/go-jimu/components v1.0.0
	golang.org/x/sync v0.0.0
)

replace (
	github.com/go-jimu/components => ../../../../testdata/stubs/components
	golang.org/x/sync => ../../../../testdata/stubs/xsync
)

module example.com/svc

go 1.26.0

require (
	github.com/go-jimu/contrib v0.0.0
	github.com/huandu/go-sqlbuilder v0.0.0
)

replace (
	github.com/go-jimu/contrib => ../../../../testdata/stubs/contrib
	github.com/huandu/go-sqlbuilder => ../../../../testdata/stubs/sqlbuilder
)

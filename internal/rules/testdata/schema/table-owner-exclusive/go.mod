module example.com/svc

go 1.26.0

require (
	github.com/go-jimu/contrib v0.0.0
	xorm.io/xorm v0.0.0
)

replace (
	github.com/go-jimu/contrib => ../../../../testdata/stubs/contrib
	xorm.io/xorm => ../../../../testdata/stubs/xorm
)

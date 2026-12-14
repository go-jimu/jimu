module example.com/svc

go 1.26.0

require (
	github.com/XSAM/otelsql v0.0.0
	github.com/go-jimu/components v1.0.0
	github.com/go-jimu/contrib v0.0.0
	xorm.io/xorm v0.0.0
	github.com/google/uuid v0.0.0
	github.com/jackc/pgx/v5 v5.0.0
)

replace (
	github.com/XSAM/otelsql => ../../../../testdata/stubs/otelsql
	github.com/go-jimu/components => ../../../../testdata/stubs/components
	github.com/go-jimu/contrib => ../../../../testdata/stubs/contrib
	xorm.io/xorm => ../../../../testdata/stubs/xorm
	github.com/google/uuid => ../../../../testdata/stubs/uuid
	github.com/jackc/pgx/v5 => ../../../../testdata/stubs/pgx
)

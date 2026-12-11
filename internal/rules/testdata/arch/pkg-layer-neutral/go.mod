module example.com/svc

go 1.26.0

require (
	github.com/hibiken/asynq v0.0.0
	github.com/go-jimu/components v1.0.0
	connectrpc.com/connect/v2 v2.0.0
	github.com/go-jimu/contrib v0.0.0
	github.com/twmb/franz-go v0.0.0
	go.uber.org/fx v0.0.0
	github.com/redis/go-redis/v9 v9.0.0
	github.com/go-sql-driver/mysql v0.0.0
	github.com/samber/oops v0.0.0
	go.opentelemetry.io/otel v0.0.0
	github.com/pkg/errors v0.0.0
	xorm.io/xorm v0.0.0
	example.com/identityidl v0.0.0
	example.com/billingidl v0.0.0
)

replace (
	github.com/hibiken/asynq => ../../../../testdata/stubs/asynq
	github.com/go-jimu/components => ../../../../testdata/stubs/components
	connectrpc.com/connect/v2 => ../../../../testdata/stubs/connect
	github.com/go-jimu/contrib => ../../../../testdata/stubs/contrib
	github.com/twmb/franz-go => ../../../../testdata/stubs/franz-go
	go.uber.org/fx => ../../../../testdata/stubs/fx
	github.com/redis/go-redis/v9 => ../../../../testdata/stubs/go-redis
	github.com/go-sql-driver/mysql => ../../../../testdata/stubs/mysql
	github.com/samber/oops => ../../../../testdata/stubs/oops
	go.opentelemetry.io/otel => ../../../../testdata/stubs/otel
	github.com/pkg/errors => ../../../../testdata/stubs/pkgerrors
	xorm.io/xorm => ../../../../testdata/stubs/xorm
	example.com/identityidl => ../../../../testdata/stubs/identityidl
	example.com/billingidl => ../../../../testdata/stubs/billingidl
)

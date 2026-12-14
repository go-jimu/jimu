package project_test

import (
	"slices"
	"testing"

	"github.com/go-jimu/jimu/internal/project"
)

func TestCategorize(t *testing.T) {
	tests := []struct {
		path string
		want []project.Category
	}{
		{"net/http", []project.Category{project.CatHTTP}},
		{"net/url", nil},
		{"log/slog", []project.Category{project.CatLog}},
		{"database/sql", []project.Category{project.CatSQL}},
		{"xorm.io/xorm", []project.Category{project.CatDatabase}},
		{"github.com/huandu/go-sqlbuilder", []project.Category{project.CatDatabase}},
		{"github.com/XSAM/otelsql", []project.Category{project.CatDatabase}},
		{"github.com/go-sql-driver/mysql", []project.Category{project.CatDatabase, project.CatDriver}},
		{"github.com/twmb/franz-go/pkg/kgo", []project.Category{project.CatKafka}},
		{"github.com/go-jimu/contrib/message/kafka", []project.Category{project.CatContrib, project.CatKafka}},
		{"github.com/go-jimu/contrib/transaction/xorm", []project.Category{project.CatContrib}},
		{"github.com/hibiken/asynq", []project.Category{project.CatTaskQueue}},
		{"github.com/redis/go-redis/v9", []project.Category{project.CatCache}},
		{"connectrpc.com/connect/v2", []project.Category{project.CatConnect}},
		{"google.golang.org/grpc", []project.Category{project.CatRPC}},
		{"google.golang.org/protobuf/types/known/timestamppb", []project.Category{project.CatRPC}},
		{"go.uber.org/fx", []project.Category{project.CatDI}},
		{"go.opentelemetry.io/otel/trace", []project.Category{project.CatOTel}},
		{"github.com/go-jimu/components/event", nil},
		{"github.com/go-jimu/components/fsm", nil},
		{"github.com/go-jimu/components/event/outbox", []project.Category{project.CatComponentsRuntime}},
		{"github.com/go-jimu/components/transaction/transactiontest", []project.Category{project.CatComponentsRuntime, project.CatTestSupport}},
		{"example.com/svc/internal/pkg/runtime/database/mysqltest", []project.Category{project.CatTestSupport}},
		{"example.com/svc/internal/pkg/runtime/database/mysqltest_test", []project.Category{project.CatTestSupport}},
		{"example.com/svc/internal/pkg/runtime/latest", nil},
		{"example.com/svc/internal/test", nil},
		{"testing", []project.Category{project.CatTestLibrary}},
		{"testing/fstest", []project.Category{project.CatTestLibrary, project.CatTestSupport}},
		{"testingx", nil},
		{"github.com/stretchr/testify/mock", []project.Category{project.CatTestLibrary}},
		{"go.uber.org/mock/gomock", []project.Category{project.CatTestLibrary}},
		{"github.com/pkg/errors", []project.Category{project.CatRetired}},
		{"github.com/samber/oops", nil},
		{"github.com/google/uuid", nil},
	}
	for _, tt := range tests {
		got := project.Categorize(tt.path)
		if !slices.Equal(got, tt.want) {
			t.Errorf("Categorize(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestRetirementNamesReplacement(t *testing.T) {
	if got := project.Replacement("github.com/pkg/errors"); got != "github.com/samber/oops" {
		t.Errorf("Replacement(github.com/pkg/errors) = %q, want github.com/samber/oops", got)
	}
}

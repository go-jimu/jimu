package project_test

import (
	"testing"

	"github.com/go-jimu/jimu/internal/project"
)

func TestClassify(t *testing.T) {
	const module = "example.com/svc"
	tests := []struct {
		path string
		want project.Role
	}{
		{module + "/internal/business/order", project.Role{Area: project.AreaBusiness, Context: "order", Layer: project.LayerRoot}},
		{module + "/internal/business/order/domain", project.Role{Area: project.AreaBusiness, Context: "order", Layer: project.LayerDomain}},
		{module + "/internal/business/order/application/query", project.Role{Area: project.AreaBusiness, Context: "order", Layer: project.LayerApplication, Sub: "query"}},
		{module + "/internal/business/order/transport/connectrpc", project.Role{Area: project.AreaBusiness, Context: "order", Layer: project.LayerTransport, Sub: "connectrpc"}},
		{module + "/internal/business/order/infrastructure/publication", project.Role{Area: project.AreaBusiness, Context: "order", Layer: project.LayerInfrastructure, Sub: "publication"}},
		{module + "/internal/business/order/utils", project.Role{Area: project.AreaBusiness, Context: "order", Layer: project.LayerUnknown, Sub: "utils"}},
		{module + "/internal/business", project.Role{Area: project.AreaBusiness}},
		{module + "/internal/pkg", project.Role{Area: project.AreaPkg}},
		{module + "/internal/pkg/database/mysqltest", project.Role{Area: project.AreaPkg, Sub: "database/mysqltest"}},
		{module + "/cmd/server", project.Role{Area: project.AreaCmd, Sub: "server"}},
		{module + "/gen/order/private/v1", project.Role{Area: project.AreaGen, Sub: "order/private/v1"}},
		{module + "/internal/tools", project.Role{Area: project.AreaOther, Sub: "internal/tools"}},
		{module + "/internal/business/order/domain_test", project.Role{Area: project.AreaBusiness, Context: "order", Layer: project.LayerDomain}},
		{"example.com/svcother/internal/pkg", project.Role{Area: project.AreaExternal}},
		{"net/http", project.Role{Area: project.AreaExternal}},
	}
	for _, tt := range tests {
		if got := project.Classify(module, tt.path); got != tt.want {
			t.Errorf("Classify(%q) = %+v, want %+v", tt.path, got, tt.want)
		}
	}
}

func TestConventionalLayout(t *testing.T) {
	const module = "example.com/svc"
	tests := []struct {
		path string
		want bool
	}{
		{module + "/internal/business/order", true},
		{module + "/internal/business/order/domain", true},
		{module + "/internal/business/order/application/eventhandler", true},
		{module + "/internal/business/order/application/task", true},
		{module + "/internal/business/order/transport/taskhandler", true},
		{module + "/internal/business/order/domain/shared", false},
		{module + "/internal/business/order/application/helpers", false},
		{module + "/internal/business/order/transport/http", false},
		{module + "/internal/business/order/models", false},
	}
	for _, tt := range tests {
		if got := project.Classify(module, tt.path).Conventional(); got != tt.want {
			t.Errorf("Classify(%q).Conventional() = %v, want %v", tt.path, got, tt.want)
		}
	}
}

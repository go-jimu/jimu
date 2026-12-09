package contract_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/contract"
	"github.com/go-jimu/jimu/internal/usage"
)

const runtime = "connectrpc.com/connect/v2"

// newService writes a module that requires the test IDL module in testdata/idl.
func newService(t *testing.T) string {
	t.Helper()
	idl, err := filepath.Abs(filepath.Join("testdata", "idl"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	gomod := "module example.com/shop\n\ngo 1.26.0\n\nrequire (\n" +
		"\tconnectrpc.com/connect/v2 v2.0.2\n\texample.com/idl v0.0.0\n\tgoogle.golang.org/protobuf v1.36.12\n)\n\n" +
		"replace example.com/idl => " + idl + "\n"
	sum, err := os.ReadFile(filepath.Join(idl, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"go.mod": []byte(gomod), "go.sum": sum} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func load(t *testing.T, importPath, service string) (contract.Contract, error) {
	t.Helper()
	return contract.Load(context.Background(), contract.Request{
		Dir: newService(t), ImportPath: importPath, Service: service, Runtime: runtime,
		Reserved: []string{"application", "query"},
	})
}

// A message package leads to its connect subpackage, and every method keeps its real signature: unary, each stream type, and messages from other packages.
func TestLoadFollowsTheRealHandlerSignatures(t *testing.T) {
	c, err := load(t, "example.com/idl/gen/billing/v1", "InvoiceService")
	if err != nil {
		t.Fatal(err)
	}
	if c.Connect != "example.com/idl/gen/billing/v1/billingv1connect" || c.ConnectAlias != "billingv1connect" || c.Service != "InvoiceService" {
		t.Fatalf("contract = %s as %s, service %s", c.Connect, c.ConnectAlias, c.Service)
	}
	want := []contract.Method{
		{
			Name:      "Get",
			Signature: "(ctx context.Context, request *commonv1.Ref) (*billingv1.Invoice, error)",
			Return:    `nil, connect.NewError(connect.CodeUnimplemented, "billing.v1.InvoiceService.Get is not implemented")`,
		},
		{
			Name:      "Watch",
			Signature: "(ctx context.Context, request *commonv1.Ref, stream billingv1connect.InvoiceServiceWatchServerStream) error",
			Return:    `connect.NewError(connect.CodeUnimplemented, "billing.v1.InvoiceService.Watch is not implemented")`,
		},
		{
			Name:      "Upload",
			Signature: "(ctx context.Context, stream billingv1connect.InvoiceServiceUploadServerStream) (*moneyv1.Amount, error)",
			Return:    `nil, connect.NewError(connect.CodeUnimplemented, "billing.v1.InvoiceService.Upload is not implemented")`,
		},
		{
			Name:      "Edit",
			Signature: "(ctx context.Context, stream billingv1connect.InvoiceServiceEditServerStream) error",
			Return:    `connect.NewError(connect.CodeUnimplemented, "billing.v1.InvoiceService.Edit is not implemented")`,
		},
	}
	if len(c.Methods) != len(want) {
		t.Fatalf("methods = %+v, want %+v", c.Methods, want)
	}
	for i := range want {
		if c.Methods[i] != want[i] {
			t.Errorf("method %d = %+v, want %+v", i, c.Methods[i], want[i])
		}
	}
	imports := map[string]string{}
	for _, imp := range c.Imports {
		if prev, ok := imports[imp.Alias]; ok {
			t.Fatalf("alias %s names both %s and %s", imp.Alias, prev, imp.Path)
		}
		imports[imp.Alias] = imp.Path
	}
	for alias, path := range map[string]string{
		"context":          "context",
		"connect":          runtime,
		"billingv1":        "example.com/idl/gen/billing/v1",
		"billingv1connect": "example.com/idl/gen/billing/v1/billingv1connect",
		"commonv1":         "example.com/idl/gen/common/v1",
		"moneyv1":          "example.com/idl/gen/money/v1",
	} {
		if imports[alias] != path {
			t.Errorf("import %s = %q, want %q (imports %v)", alias, imports[alias], path, c.Imports)
		}
	}
}

// The connect package itself is accepted, and an alias never takes a reserved name.
func TestLoadAcceptsTheConnectPackageAndAvoidsReservedNames(t *testing.T) {
	c, err := contract.Load(context.Background(), contract.Request{
		Dir: newService(t), ImportPath: "example.com/idl/gen/billing/v1/billingv1connect", Service: "RefundService",
		Runtime: runtime, Reserved: []string{"emptypb"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Methods) != 1 || !strings.HasSuffix(c.Methods[0].Signature, "(*emptypb2.Empty, error)") {
		t.Fatalf("methods = %+v, want Refund returning *emptypb2.Empty", c.Methods)
	}
}

// What the caller has to change is a usage error that names the change.
func TestLoadRejects(t *testing.T) {
	for name, tc := range map[string]struct {
		importPath, service string
		want                []string
	}{
		"several services without --service": {
			"example.com/idl/gen/billing/v1", "", []string{"--service", "InvoiceService", "RefundService"},
		},
		"unknown service": {
			"example.com/idl/gen/billing/v1", "PaymentService", []string{"--service", "InvoiceService"},
		},
		"connect major version mismatch": {
			"example.com/idl/gen/legacy/v1", "", []string{"connectrpc.com/connect", runtime},
		},
		"package without services": {
			"example.com/idl/gen/common/v1", "", []string{"protoc-gen-connect-go"},
		},
		"module not required": {
			"example.com/billing/gen/billing/v1", "", []string{"go get example.com/billing/gen/billing/v1"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := load(t, tc.importPath, tc.service)
			if !errors.Is(err, usage.ErrUsage) {
				t.Fatalf("Load() error = %v, want %v", err, usage.ErrUsage)
			}
			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %q", err, want)
				}
			}
		})
	}
}

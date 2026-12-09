package toolchain_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/toolchain"
)

type fakeVersion struct {
	version string
	err     error
}

func (v fakeVersion) Version(context.Context, string) (string, error) { return v.version, v.err }

func TestRequireBuf(t *testing.T) {
	failure := errors.New("buf crashed")
	tests := []struct {
		name    string
		buf     fakeVersion
		want    string
		isError error
	}{
		{"same version", fakeVersion{version: "1.67.0"}, "", nil},
		{"newer version", fakeVersion{version: "v1.70.1"}, "", nil},
		{"missing", fakeVersion{err: toolchain.ErrMissing}, "buf v1.67.0 or newer is missing from PATH; install it with go install github.com/bufbuild/buf/cmd/buf@v1.67.0", toolchain.ErrMissing},
		{"older", fakeVersion{version: "1.50.0"}, "buf 1.50.0 is older than BUF_VERSION v1.67.0; install it with go install github.com/bufbuild/buf/cmd/buf@v1.67.0", toolchain.ErrOutdated},
		{"unreadable version", fakeVersion{version: "dev"}, "buf dev is older than BUF_VERSION v1.67.0", toolchain.ErrOutdated},
		{"other failure", fakeVersion{err: failure}, "buf crashed", failure},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := toolchain.RequireBuf(t.Context(), tt.buf, ".", "v1.67.0")
			if tt.want == "" {
				if err != nil {
					t.Fatalf("RequireBuf = %v, want nil", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) || !errors.Is(err, tt.isError) {
				t.Errorf("RequireBuf = %v, want %q wrapping %v", err, tt.want, tt.isError)
			}
		})
	}
}

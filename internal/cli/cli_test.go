package cli_test

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/cli"
)

func TestMain(m *testing.M) {
	if err := os.Setenv("JIMU_CACHE", "off"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func TestRun(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{name: "no command prints usage as an error", args: nil, wantCode: cli.ExitUsage, wantStderr: "Usage: jimu"},
		{name: "help prints usage", args: []string{"help"}, wantCode: cli.ExitOK, wantStdout: "Usage: jimu"},
		{name: "unknown command", args: []string{"deploy"}, wantCode: cli.ExitUsage, wantStderr: `unknown command "deploy"`},
		{name: "planned command", args: []string{"add", "order"}, wantCode: cli.ExitUsage, wantStderr: "jimu add is not implemented yet"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cli.Run(tt.args, &stdout, &stderr)
			if code != tt.wantCode {
				t.Fatalf("Run(%q) = %d, want %d", tt.args, code, tt.wantCode)
			}
			assertContains(t, "stdout", stdout.String(), tt.wantStdout)
			assertContains(t, "stderr", stderr.String(), tt.wantStderr)
		})
	}
}

func assertContains(t *testing.T, stream, got, want string) {
	t.Helper()
	if want == "" {
		if got != "" {
			t.Errorf("%s = %q, want empty", stream, got)
		}
		return
	}
	if !strings.Contains(got, want) {
		t.Errorf("%s = %q, want it to contain %q", stream, got, want)
	}
}

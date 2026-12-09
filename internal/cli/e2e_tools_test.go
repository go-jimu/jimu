package cli_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
)

var golangciLintVersion = regexp.MustCompile(`(?m)^GOLANGCI_LINT_VERSION \?= (\S+)$`)

// withGolangciLint builds the golangci-lint the skeleton Makefile pins once for a full end-to-end run and points GOLANGCI_LINT at it for every generated service, returning a cleanup.
func withGolangciLint() (func(), error) {
	if os.Getenv("JIMU_E2E") != "full" || os.Getenv("GOLANGCI_LINT") != "" {
		return func() {}, nil
	}
	makefile, err := os.ReadFile(filepath.Join("..", "skeleton", "base", "files", "Makefile.tmpl"))
	if err != nil {
		return nil, err
	}
	match := golangciLintVersion.FindSubmatch(makefile)
	if match == nil {
		return nil, fmt.Errorf("the skeleton Makefile pins no GOLANGCI_LINT_VERSION")
	}
	bin, err := os.MkdirTemp("", "jimu-e2e-tools-")
	if err != nil {
		return nil, err
	}
	cleanup := func() { _ = os.RemoveAll(bin) }
	cmd := exec.Command("go", "install", "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@"+string(match[1]))
	cmd.Env = append(os.Environ(), "GOBIN="+bin, "GOWORK=off")
	if output, err := cmd.CombinedOutput(); err != nil {
		cleanup()
		return nil, fmt.Errorf("go install golangci-lint %s: %w\n%s", match[1], err, output)
	}
	if err := os.Setenv("GOLANGCI_LINT", filepath.Join(bin, "golangci-lint")); err != nil {
		cleanup()
		return nil, err
	}
	return cleanup, nil
}

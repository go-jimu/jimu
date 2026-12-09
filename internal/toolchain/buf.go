package toolchain

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Buf runs buf, which local contracts need.
type Buf struct{}

// BufAnnotation is one breaking change buf reports; Path is relative to the buf workspace and empty for a deleted file.
type BufAnnotation struct {
	Path    string `json:"path"`
	Line    int    `json:"start_line"`
	Column  int    `json:"start_column"`
	Type    string `json:"type"`
	Message string `json:"message"`
}

const bufFoundAnnotations = 100

// Version returns what buf --version prints, such as 1.67.0.
func (Buf) Version(ctx context.Context, dir string) (string, error) {
	out, err := output(ctx, dir, "buf", "--version")
	return strings.TrimSpace(out), err
}

// Breaking runs buf breaking in dir against the input, limited to paths, and returns the breaking changes it finds.
func (Buf) Breaking(ctx context.Context, dir, against string, paths []string) ([]BufAnnotation, error) {
	path, err := exec.LookPath("buf")
	if err != nil {
		return nil, fmt.Errorf("%w: install buf and put it on PATH: %w", ErrMissing, err)
	}
	args := []string{"breaking", "--error-format=json", "--against", against}
	for _, p := range paths {
		args = append(args, "--path", p)
	}
	cmd := exec.CommandContext(ctx, path, args...) //nolint:gosec // The command is fixed; the against input and paths come from git and the module's own files.
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return nil, nil
	case errors.As(err, &exit) && exit.ExitCode() == bufFoundAnnotations:
		return parseAnnotations(stdout.Bytes())
	}
	return nil, fmt.Errorf("buf %s in %s: %w\n%s", strings.Join(args, " "), dir, err, strings.TrimSpace(stdout.String()+stderr.String()))
}

func parseAnnotations(out []byte) ([]BufAnnotation, error) {
	var annotations []BufAnnotation
	s := bufio.NewScanner(bytes.NewReader(out))
	for s.Scan() {
		line := bytes.TrimSpace(s.Bytes())
		if len(line) == 0 {
			continue
		}
		var a BufAnnotation
		if err := json.Unmarshal(line, &a); err != nil {
			return nil, fmt.Errorf("read buf breaking output %q: %w", line, err)
		}
		annotations = append(annotations, a)
	}
	return annotations, s.Err()
}

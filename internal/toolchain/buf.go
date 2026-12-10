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

// BufAnnotation is one breaking change buf reports; Path is relative to the buf workspace and empty for a deleted file.
type BufAnnotation struct {
	Path    string `json:"path"`
	Line    int    `json:"start_line"`
	Column  int    `json:"start_column"`
	Type    string `json:"type"`
	Message string `json:"message"`
}

const bufFoundAnnotations = 100

// Breaking runs buf breaking in dir against the input, limited to paths, and returns the breaking changes it finds.
func (Buf) Breaking(ctx context.Context, dir, against string, paths []string) ([]BufAnnotation, error) {
	args := []string{"breaking", "--error-format=json", "--against", against}
	for _, p := range paths {
		args = append(args, "--path", p)
	}
	stdout, stderr, err := execute(ctx, dir, "buf", args...)
	var exit *exec.ExitError
	switch {
	case err == nil:
		return nil, nil
	case errors.As(err, &exit) && exit.ExitCode() == bufFoundAnnotations:
		annotations, err := parseAnnotations([]byte(stdout))
		if err != nil {
			return nil, err
		}
		return annotations, compileError(annotations)
	}
	return nil, failed(dir, "buf", args, stdout, stderr, err)
}

func compileError(annotations []BufAnnotation) error {
	var failures []string
	for _, a := range annotations {
		if a.Type == "COMPILE" {
			failures = append(failures, fmt.Sprintf("%s:%d:%d: %s", a.Path, a.Line, a.Column, a.Message))
		}
	}
	if len(failures) == 0 {
		return nil
	}
	return fmt.Errorf("buf breaking compares only contracts that compile, and the work tree or the revision it is compared with fails to compile on:\n  %s\nfix the imports or the module paths in buf.yaml until buf build passes on both", strings.Join(failures, "\n  "))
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

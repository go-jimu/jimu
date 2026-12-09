package toolchain

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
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
		return parseAnnotations([]byte(stdout))
	}
	return nil, failed(dir, "buf", args, stdout, stderr, err)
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

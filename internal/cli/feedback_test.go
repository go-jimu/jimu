package cli_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/cli"
	"github.com/go-jimu/jimu/internal/create"
)

func runFeedback(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	env := cli.Env{Stdout: &stdout, Stderr: &stderr, Jimu: create.Jimu{Version: "v0.4.0"}, Dir: t.TempDir()}
	return env.Run(append([]string{"feedback"}, args...)), stdout.String(), stderr.String()
}

func TestFeedbackListsTheKindsWithoutOne(t *testing.T) {
	code, stdout, stderr := runFeedback(t)
	if code != cli.ExitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %s", code, stderr)
	}
	for _, want := range []string{"go-jimu/jimu", "  problem ", "  question ", "  idea ", "  praise ", "go tool jimu feedback <kind>"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, stdout)
		}
	}
}

func TestFeedbackPrintsTheGuideAsTextAndAsJSON(t *testing.T) {
	code, text, stderr := runFeedback(t, "idea")
	if code != cli.ExitOK || !strings.HasPrefix(text, "# Feedback to go-jimu/jimu: idea\n") {
		t.Fatalf("exit = %d, stderr = %s, stdout:\n%s", code, stderr, text)
	}

	code, stdout, stderr := runFeedback(t, "--json", "idea")
	var result struct {
		Kind, Repository, Title, Body, Guide string
	}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil || code != cli.ExitOK {
		t.Fatalf("exit = %d, stderr = %s, stdout is not JSON (%v):\n%s", code, stderr, err, stdout)
	}
	if result.Kind != "idea" || result.Repository != "go-jimu/jimu" || result.Title != "feedback(idea): <summary>" ||
		!strings.Contains(result.Body, "- jimu: v0.4.0\n") || result.Guide != text {
		t.Fatalf("result = %+v, want the idea guide printed as text", result)
	}
}

func TestFeedbackExitCodes(t *testing.T) {
	for name, args := range map[string][]string{
		"unknown kind": {"bug"},
		"two kinds":    {"idea", "praise"},
		"unknown flag": {"--send", "idea"},
	} {
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := runFeedback(t, append([]string{"--json"}, args...)...)
			var failure struct {
				Error string `json:"error"`
				Code  int    `json:"code"`
			}
			if err := json.Unmarshal([]byte(stderr), &failure); err != nil {
				t.Fatalf("stderr is not JSON: %v\n%s", err, stderr)
			}
			if code != cli.ExitUsage || failure.Code != cli.ExitUsage || failure.Error == "" || stdout != "" {
				t.Fatalf("exit = %d, stdout = %q, stderr = %s, want exit 2", code, stdout, stderr)
			}
		})
	}
}

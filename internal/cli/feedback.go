package cli

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/go-jimu/jimu/internal/feedback"
)

const feedbackUsage = "Usage: jimu feedback [--json] [problem|question|idea|praise]"

type feedbackResult struct {
	Kind       string `json:"kind"`
	Repository string `json:"repository"`
	Title      string `json:"title"`
	Body       string `json:"body"`
	// Guide is how to send the feedback, as Markdown.
	Guide string `json:"guide"`
}

type feedbackKind struct {
	Kind    string `json:"kind"`
	Summary string `json:"summary"`
}

func runFeedback(env Env, args []string) int {
	flags := flag.NewFlagSet("feedback", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	asJSON := flags.Bool("json", false, "print the result and diagnostics as JSON")
	positional, err := parseInterspersed(flags, args)
	if err == nil && len(positional) > 1 {
		err = errors.New("pass one kind of feedback")
	}
	if err != nil {
		return report(env, "feedback", *asJSON, ExitUsage, fmt.Errorf("%w\n%s", err, feedbackUsage))
	}
	if len(positional) == 0 {
		writeFeedbackKinds(env.Stdout, *asJSON)
		return ExitOK
	}
	kind, err := feedback.Lookup(positional[0])
	if err != nil {
		return report(env, "feedback", *asJSON, exitCode(err), err)
	}
	environment, err := feedback.Read(cmp.Or(env.Dir, "."), env.Jimu.Version)
	if err != nil {
		return report(env, "feedback", *asJSON, exitCode(err), err)
	}
	guide, err := feedback.New(kind, environment)
	if err != nil {
		return report(env, "feedback", *asJSON, exitCode(err), err)
	}
	if *asJSON {
		_ = newEncoder(env.Stdout).Encode(feedbackResult{Kind: kind.Name, Repository: guide.Repository, Title: guide.Title, Body: guide.Body, Guide: guide.Text})
		return ExitOK
	}
	fmt.Fprint(env.Stdout, guide.Text)
	return ExitOK
}

func writeFeedbackKinds(w io.Writer, asJSON bool) {
	if asJSON {
		kinds := make([]feedbackKind, len(feedback.Kinds))
		for i, k := range feedback.Kinds {
			kinds[i] = feedbackKind{Kind: k.Name, Summary: k.Summary}
		}
		_ = newEncoder(w).Encode(struct {
			Repository string         `json:"repository"`
			Kinds      []feedbackKind `json:"kinds"`
		}{feedback.Repository, kinds})
		return
	}
	fmt.Fprintf(w, "Feedback goes to %s as a GitHub issue. Pick a kind; go tool jimu feedback <kind> prints how to send it.\n\n", feedback.Repository)
	for _, k := range feedback.Kinds {
		fmt.Fprintf(w, "  %-8s %s\n", k.Name, k.Summary)
	}
}

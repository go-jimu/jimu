package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const module = "github.com/go-jimu/jimu"

func main() {
	base := flag.String("base", "", "the released jimu version to compare against, such as v0.4.2")
	flag.Parse()
	if *base == "" || flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, `usage: make census BASE=<version> SERVICES="<dir> ..."`)
		os.Exit(2)
	}
	if err := run(context.Background(), *base, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, "census:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, base string, dirs []string) error {
	tmp, err := os.MkdirTemp("", "jimu-census-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	baseBin, headBin := filepath.Join(tmp, "base", "jimu"), filepath.Join(tmp, "head", "jimu")
	install := exec.CommandContext(ctx, "go", "install", module+"@"+base)
	install.Env = append(os.Environ(), "GOBIN="+filepath.Dir(baseBin), "GOFLAGS=-mod=mod")
	install.Dir = tmp
	if out, err := install.CombinedOutput(); err != nil {
		return fmt.Errorf("install %s: %w\n%s", base, err, out)
	}
	if out, err := exec.CommandContext(ctx, "go", "build", "-o", headBin, ".").CombinedOutput(); err != nil {
		return fmt.Errorf("build the working tree: %w\n%s", err, out)
	}
	var services []Service
	for _, dir := range dirs {
		exemptions, err := readExemptions(dir)
		if err != nil {
			return err
		}
		services = append(services, Service{
			Name:       filepath.Base(dir),
			Base:       lint(ctx, baseBin, dir),
			Head:       lint(ctx, headBin, dir),
			Exemptions: exemptions,
		})
	}
	Render(os.Stdout, base, services)
	return nil
}

func lint(ctx context.Context, bin, dir string) Run {
	cmd := exec.CommandContext(ctx, bin, "lint", "--json", "./...")
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()
	var out struct {
		Diagnostics []Finding `json:"diagnostics"`
		Exemptions  struct {
			Problems []struct {
				Rule    string `json:"rule"`
				Scope   string `json:"scope"`
				Message string `json:"message"`
			} `json:"problems"`
		} `json:"exemptions"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		return Run{Err: strings.TrimSpace(fmt.Sprintf("%v\n%s", runErr, tail(stderr.String(), 20)))}
	}
	r := Run{Findings: out.Diagnostics}
	for _, p := range out.Exemptions.Problems {
		r.Problems = append(r.Problems, fmt.Sprintf("`%s` at `%s`: %s", p.Rule, p.Scope, p.Message))
	}
	return r
}

func readExemptions(dir string) ([]Exemption, error) {
	data, err := os.ReadFile(filepath.Join(dir, "jimu.lint.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var file struct {
		Exemptions []Exemption `json:"exemptions"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Join(dir, "jimu.lint.json"), err)
	}
	return file.Exemptions, nil
}

func tail(text string, n int) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

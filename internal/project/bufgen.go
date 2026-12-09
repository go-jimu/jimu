package project

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

// DefaultGenRoot is the generated-code root when buf.gen.yaml names none.
const DefaultGenRoot = "gen"

type bufGen struct {
	Plugins []struct {
		Local  any    `yaml:"local"`
		Remote string `yaml:"remote"`
		Out    string `yaml:"out"`
	} `yaml:"plugins"`
}

func (a *Artifacts) readBufGen(root string) error {
	a.GenRoot = DefaultGenRoot
	data, err := os.ReadFile(filepath.Join(root, "buf.gen.yaml"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read buf.gen.yaml: %w", err)
	}
	var g bufGen
	if err := yaml.Unmarshal(data, &g); err != nil {
		return fmt.Errorf("read buf.gen.yaml: %w", err)
	}
	first := ""
	for _, p := range g.Plugins {
		if p.Out == "" {
			continue
		}
		out := path.Clean(strings.TrimPrefix(p.Out, "./"))
		if first == "" {
			first = out
		}
		if generatesGo(p.Local, p.Remote) {
			a.GenRoot = out
			return nil
		}
	}
	if first != "" {
		a.GenRoot = first
	}
	return nil
}

func generatesGo(local any, remote string) bool {
	if strings.Contains(remote, "protocolbuffers/go") {
		return true
	}
	switch l := local.(type) {
	case string:
		return path.Base(l) == "protoc-gen-go"
	case []any:
		for _, part := range l {
			if s, ok := part.(string); ok && path.Base(s) == "protoc-gen-go" {
				return true
			}
		}
	}
	return false
}

// inGenRoot reports whether the module-relative path rel lies under the generated-code root.
func (a *Artifacts) inGenRoot(rel string) bool {
	return a.GenRoot != "" && (rel == a.GenRoot || strings.HasPrefix(rel, a.GenRoot+"/"))
}

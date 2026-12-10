package add

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/usage"
	"go.yaml.in/yaml/v3"
)

const connectModule = "connectrpc.com/connect"

// service is what add reads from the service before planning.
type service struct {
	module  string
	connect string
	require map[string]project.Requirement
}

func readService(dir string) (service, error) {
	gomod, err := project.ReadGoMod(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return service{}, usage.Wrap(fmt.Errorf("%s has no go.mod; run add from the service's module root", dir))
	}
	if err != nil {
		return service{}, err
	}
	if gomod.Module == "" {
		return service{}, usage.Wrap(errors.New("go.mod declares no module; run add from the service's module root"))
	}
	s := service{module: gomod.Module, require: map[string]project.Requirement{}}
	for _, r := range gomod.Requires {
		s.require[r.Path] = r
		isConnect := r.Path == connectModule || strings.HasPrefix(r.Path, connectModule+"/v")
		if isConnect && !r.Indirect && r.Path > s.connect {
			s.connect = r.Path
		}
	}
	return s, nil
}

// choice describes the directories one flag picks among, such as the entries under cmd/.
type choice struct {
	kind, kinds, parent, holds, flag string
}

// pick returns the one directory among found that value names, or the only one when value is empty.
func (c choice) pick(value string, found []string) (string, error) {
	if value != "" {
		if slices.Contains(found, value) {
			return value, nil
		}
		return "", usage.Wrap(fmt.Errorf("%s/%s holds no %s; pass one of %s with %s", c.parent, value, c.holds, strings.Join(found, ", "), c.flag))
	}
	switch len(found) {
	case 0:
		return "", usage.Wrap(fmt.Errorf("the service has no %s under %s/; add runs in a service jimu new created", c.kind, c.parent))
	case 1:
		return found[0], nil
	}
	return "", usage.Wrap(fmt.Errorf("the service has the %s %s under %s/; pick one with %s", c.kinds, strings.Join(found, ", "), c.parent, c.flag))
}

// subdirs returns the directories under dir/parent that hold a file matching pattern.
func subdirs(dir, parent, pattern string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(dir, parent))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var found []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		matches, err := filepath.Glob(filepath.Join(dir, parent, e.Name(), pattern))
		if err != nil {
			return nil, err
		}
		if len(matches) > 0 {
			found = append(found, e.Name())
		}
	}
	return found, nil
}

func exists(dir, rel string) bool {
	_, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(rel)))
	return err == nil
}

// sectionNames returns the top-level keys of a YAML document.
func sectionNames(doc []byte) (map[string]bool, error) {
	var sections map[string]yaml.Node
	if err := yaml.Unmarshal(doc, &sections); err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for name := range sections {
		names[name] = true
	}
	return names, nil
}

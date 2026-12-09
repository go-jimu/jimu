package add

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/go-jimu/jimu/internal/skeleton"
	"golang.org/x/mod/modfile"
)

const connectModule = "connectrpc.com/connect"

var bufVersionLine = regexp.MustCompile(`(?m)^BUF_VERSION\s*\?=\s*(\S+)`)

// service is what add reads from the service before planning.
type service struct {
	module  string
	connect string
	require map[string]modfile.Require
}

func readService(dir string) (service, error) {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod")) //nolint:gosec // go.mod of the directory add runs in.
	if errors.Is(err, fs.ErrNotExist) {
		return service{}, usage(fmt.Errorf("%s has no go.mod; run add from the service's module root", dir))
	}
	if err != nil {
		return service{}, err
	}
	file, err := modfile.Parse("go.mod", data, nil)
	if err != nil {
		return service{}, err
	}
	if file.Module == nil {
		return service{}, usage(errors.New("go.mod declares no module; run add from the service's module root"))
	}
	s := service{module: file.Module.Mod.Path, require: map[string]modfile.Require{}}
	for _, r := range file.Require {
		s.require[r.Mod.Path] = *r
		isConnect := r.Mod.Path == connectModule || strings.HasPrefix(r.Mod.Path, connectModule+"/v")
		if isConnect && !r.Indirect && r.Mod.Path > s.connect {
			s.connect = r.Mod.Path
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
		return "", usage(fmt.Errorf("%s/%s holds no %s; pass one of %s with %s", c.parent, value, c.holds, strings.Join(found, ", "), c.flag))
	}
	switch len(found) {
	case 0:
		return "", usage(fmt.Errorf("the service has no %s under %s/; add runs in a service jimu new created", c.kind, c.parent))
	case 1:
		return found[0], nil
	}
	return "", usage(fmt.Errorf("the service has the %s %s under %s/; pick the one for this context with %s", c.kinds, strings.Join(found, ", "), c.parent, c.flag))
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

// bufVersion returns the BUF_VERSION the service's Makefile pins, or the skeleton's when the Makefile pins none.
func bufVersion(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "Makefile")) //nolint:gosec // Makefile of the directory add runs in.
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if m := bufVersionLine.FindSubmatch(data); m != nil {
		return string(m[1]), nil
	}
	data, err = fs.ReadFile(skeleton.FS, path.Join(skeleton.Base, "files", "Makefile.tmpl"))
	if err != nil {
		return "", err
	}
	m := bufVersionLine.FindSubmatch(data)
	if m == nil {
		return "", errors.New("the skeleton Makefile pins no BUF_VERSION")
	}
	return string(m[1]), nil
}

func exists(dir, rel string) bool {
	_, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(rel)))
	return err == nil
}

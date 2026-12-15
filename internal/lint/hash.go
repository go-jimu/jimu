package lint

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"maps"
	"os"
	"slices"

	"golang.org/x/tools/go/packages"

	"github.com/go-jimu/jimu/internal/project"
)

type hasher struct {
	model *project.Model
	memo  map[string]string
}

func newHasher(m *project.Model) *hasher {
	return &hasher{model: m, memo: map[string]string{}}
}

func (h *hasher) pkg(p *packages.Package) (string, error) {
	if sum, ok := h.memo[p.ID]; ok {
		return sum, nil
	}
	w := sha256.New()
	fmt.Fprintf(w, "package %s %s\n", p.ID, p.Name)
	if err := h.source(w, p); err != nil {
		return "", err
	}
	if h.model != nil {
		if c, ok := h.model.Contract(p.PkgPath); ok {
			fmt.Fprintf(w, "contract %+v\n", c)
		}
	}
	for _, path := range slices.Sorted(maps.Keys(p.Imports)) {
		dep, err := h.pkg(p.Imports[path])
		if err != nil {
			return "", err
		}
		fmt.Fprintf(w, "import %s %s\n", path, dep)
		if h.model != nil {
			if mod := h.model.ModuleOf(path); mod != "" {
				fmt.Fprintf(w, "dep-module %s %s\n", path, mod)
			}
			if c, ok := h.model.Contract(path); ok {
				fmt.Fprintf(w, "dep-contract %s %+v\n", path, c)
			}
		}
	}
	sum := hex.EncodeToString(w.Sum(nil))
	h.memo[p.ID] = sum
	return sum, nil
}

func (h *hasher) source(w hash.Hash, p *packages.Package) error {
	files := slices.Concat(p.GoFiles, p.OtherFiles)
	switch mod := p.Module; {
	case mod != nil && mod.Main:
		return hashContents(w, files)
	case mod != nil && mod.Replace != nil && mod.Replace.Version != "":
		fmt.Fprintf(w, "module %s@%s\n", mod.Replace.Path, mod.Replace.Version)
	case mod != nil && mod.Replace == nil && mod.Version != "":
		fmt.Fprintf(w, "module %s@%s\n", mod.Path, mod.Version)
	default:
		return hashStats(w, files)
	}
	return nil
}

func hashContents(w hash.Hash, files []string) error {
	for _, name := range files {
		f, err := os.Open(name)
		if err != nil {
			return fmt.Errorf("hash %s: %w", name, err)
		}
		fmt.Fprintf(w, "file %s\n", name)
		_, err = io.Copy(w, f)
		_ = f.Close()
		if err != nil {
			return fmt.Errorf("hash %s: %w", name, err)
		}
	}
	return nil
}

func hashStats(w hash.Hash, files []string) error {
	for _, name := range files {
		info, err := os.Stat(name)
		if err != nil {
			return fmt.Errorf("hash %s: %w", name, err)
		}
		fmt.Fprintf(w, "file %s %d %d\n", name, info.Size(), info.ModTime().UnixNano())
	}
	return nil
}

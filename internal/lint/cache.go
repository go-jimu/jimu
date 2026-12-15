package lint

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"time"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

const (
	cacheFormat    = "jimu-lint-cache-v2"
	cacheTrimEvery = 24 * time.Hour
	cacheKeepFor   = 5 * 24 * time.Hour
	cacheTouchAge  = time.Hour
	cacheTrimFile  = "trimmed"
)

type entry struct {
	Diagnostics  []Diagnostic               `json:"diagnostics"`
	Facts        map[string]json.RawMessage `json:"facts"`
	ObjectFacts  pkgObjectFacts             `json:"object_facts,omitempty"`
	PackageFacts pkgPackageFacts            `json:"package_facts,omitempty"`
}

type store struct {
	dir   string
	base  string
	facts string
	now   time.Time

	mu      sync.Mutex
	failure error
}

func openStore(cfg Config, pl *plan, mode project.Mode, m *project.Model) *store {
	if cfg.CacheDir == "" || cfg.Version == "" || !pl.cacheable() {
		return nil
	}
	model := m.PackageFingerprint()
	h := sha256.New()
	fmt.Fprintf(h, "%s\nversion %s\nmode %d\ntags %v\nmodel %s\n", cacheFormat, cfg.Version, mode, project.BuildTags, model)
	for _, id := range pl.ruleIDs() {
		fmt.Fprintf(h, "rule %s\n", id)
	}
	f := sha256.New()
	fmt.Fprintf(f, "%s\nfacts\nversion %s\nmode %d\ntags %v\nmodel %s\n", cacheFormat, cfg.Version, mode, project.BuildTags, model)
	for _, a := range pl.factAnalyzers {
		fmt.Fprintf(f, "analyzer %s\n", a.Name)
	}
	s := &store{dir: filepath.Join(cfg.CacheDir, "lint"), base: hex.EncodeToString(h.Sum(nil)), facts: hex.EncodeToString(f.Sum(nil)), now: cfg.Now}
	s.trim()
	return s
}

func (pl *plan) cacheable() bool {
	for a := range pl.facts {
		if a.ResultType == nil {
			return false
		}
	}
	return true
}

func (pl *plan) ruleIDs() []string {
	var ids []string
	for _, r := range pl.rules {
		ids = append(ids, r.ID)
	}
	for _, r := range pl.globals {
		ids = append(ids, r.ID)
	}
	slices.Sort(ids)
	return ids
}

func (s *store) key(unitID, unitHash string) string {
	sum := sha256.Sum256([]byte(s.base + "\n" + unitID + "\n" + unitHash))
	return hex.EncodeToString(sum[:])
}

func (s *store) factKey(unitID, unitHash string) string {
	sum := sha256.Sum256([]byte(s.facts + "\n" + unitID + "\n" + unitHash))
	return hex.EncodeToString(sum[:])
}

func (s *store) path(key string) string {
	return filepath.Join(s.dir, key[:2], key)
}

func (s *store) get(key string) (*entry, bool) {
	path := s.path(key)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var e entry
	if err := json.Unmarshal(data, &e); err != nil {
		return nil, false
	}
	if info, err := os.Stat(path); err == nil && s.now.Sub(info.ModTime()) > cacheTouchAge {
		_ = os.Chtimes(path, s.now, s.now)
	}
	return &e, true
}

func (s *store) put(key string, e *entry) {
	data, err := json.Marshal(e)
	if err == nil {
		err = writeAtomic(s.path(key), data)
	}
	if err != nil {
		s.fail(err)
	}
}

func (s *store) fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failure = errors.Join(s.failure, err)
}

func (s *store) warning() string {
	if s == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failure == nil {
		return ""
	}
	return fmt.Sprintf("the lint cache in %s took no new results (%v); results stay correct and the next run analyses those packages again; make the directory writable or set JIMU_CACHE to a writable directory", s.dir, s.failure)
}

func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return nil
}

func (s *store) trim() {
	marker := filepath.Join(s.dir, cacheTrimFile)
	if info, err := os.Stat(marker); err == nil && s.now.Sub(info.ModTime()) < cacheTrimEvery {
		return
	}
	root, err := os.OpenRoot(s.dir)
	if err == nil {
		_ = fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || path == cacheTrimFile {
				return nil
			}
			if info, err := d.Info(); err == nil && s.now.Sub(info.ModTime()) > cacheKeepFor {
				_ = root.Remove(path)
			}
			return nil
		})
		_ = root.Close()
	}
	if err := writeAtomic(marker, nil); err == nil {
		_ = os.Chtimes(marker, s.now, s.now)
	}
}

func encodeEntry(u *unit, pl *plan, fs *factStore) (*entry, error) {
	objs, pkgs := fs.snapshot(u.pkg.PkgPath, pl.factAnalyzers)
	e := &entry{Diagnostics: u.diags, Facts: map[string]json.RawMessage{}, ObjectFacts: objs, PackageFacts: pkgs}
	for a := range pl.facts {
		data, err := json.Marshal(u.results[a])
		if err != nil {
			return nil, fmt.Errorf("encode the %s facts of %s: %w", a.Name, u.pkg.PkgPath, err)
		}
		e.Facts[a.Name] = data
	}
	return e, nil
}

func decodeEntry(e *entry, u *unit, pl *plan, fs *factStore) bool {
	results := map[*analysis.Analyzer]any{}
	for a := range pl.facts {
		data, ok := e.Facts[a.Name]
		if !ok {
			return false
		}
		if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
			continue
		}
		v := reflect.New(a.ResultType)
		if err := json.Unmarshal(data, v.Interface()); err != nil {
			return false
		}
		results[a] = v.Elem().Interface()
	}
	u.diags = e.Diagnostics
	u.results = results
	fs.load(u.pkg.PkgPath, e.ObjectFacts, e.PackageFacts)
	return true
}

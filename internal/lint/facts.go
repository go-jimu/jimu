package lint

import (
	"encoding/json"
	"go/types"
	"reflect"
	"sync"

	"golang.org/x/tools/go/analysis"
)

type (
	pkgObjectFacts  map[string]map[string]map[string]json.RawMessage
	pkgPackageFacts map[string]map[string]json.RawMessage
)

type factStore struct {
	mu   sync.RWMutex
	objs map[string]map[string]map[string]map[string]json.RawMessage
	pkgs map[string]map[string]map[string]json.RawMessage
}

func newFactStore() *factStore {
	return &factStore{
		objs: map[string]map[string]map[string]map[string]json.RawMessage{},
		pkgs: map[string]map[string]map[string]json.RawMessage{},
	}
}

func factTypeName(f analysis.Fact) string {
	t := reflect.TypeOf(f)
	if t == nil {
		return ""
	}
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t.PkgPath() + "." + t.Name()
}

func objectKey(obj types.Object) (pkgPath, key string, ok bool) {
	if obj == nil || obj.Pkg() == nil {
		return "", "", false
	}
	pkgPath = obj.Pkg().Path()
	if fn, isFunc := obj.(*types.Func); isFunc {
		fn = fn.Origin()
		if sig := fn.Signature(); sig != nil && sig.Recv() != nil {
			base := recvBaseName(sig.Recv().Type())
			if base == "" {
				return "", "", false
			}
			return pkgPath, base + "." + fn.Name(), true
		}
		return pkgPath, fn.Name(), true
	}
	if obj.Parent() != obj.Pkg().Scope() {
		return "", "", false
	}
	return pkgPath, obj.Name(), true
}

func recvBaseName(t types.Type) string {
	t = types.Unalias(t)
	if ptr, ok := t.(*types.Pointer); ok {
		t = types.Unalias(ptr.Elem())
	}
	named, ok := t.(*types.Named)
	if !ok || named.Obj() == nil {
		return ""
	}
	return named.Obj().Name()
}

func (s *factStore) exportObject(analyzer, pkgPath string, obj types.Object, fact analysis.Fact) {
	objPkg, key, ok := objectKey(obj)
	if !ok || objPkg != pkgPath {
		return
	}
	name := factTypeName(fact)
	data, err := json.Marshal(fact)
	if name == "" || err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	byPkg := s.objs[analyzer]
	if byPkg == nil {
		byPkg = map[string]map[string]map[string]json.RawMessage{}
		s.objs[analyzer] = byPkg
	}
	byObj := byPkg[pkgPath]
	if byObj == nil {
		byObj = map[string]map[string]json.RawMessage{}
		byPkg[pkgPath] = byObj
	}
	byType := byObj[key]
	if byType == nil {
		byType = map[string]json.RawMessage{}
		byObj[key] = byType
	}
	byType[name] = data
}

func (s *factStore) importObject(analyzer string, obj types.Object, ptr analysis.Fact) bool {
	pkgPath, key, ok := objectKey(obj)
	if !ok {
		return false
	}
	name := factTypeName(ptr)
	s.mu.RLock()
	data, found := s.objs[analyzer][pkgPath][key][name]
	s.mu.RUnlock()
	if !found {
		return false
	}
	return json.Unmarshal(data, ptr) == nil
}

func (s *factStore) exportPackage(analyzer, pkgPath string, fact analysis.Fact) {
	name := factTypeName(fact)
	data, err := json.Marshal(fact)
	if name == "" || err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	byPkg := s.pkgs[analyzer]
	if byPkg == nil {
		byPkg = map[string]map[string]json.RawMessage{}
		s.pkgs[analyzer] = byPkg
	}
	byType := byPkg[pkgPath]
	if byType == nil {
		byType = map[string]json.RawMessage{}
		byPkg[pkgPath] = byType
	}
	byType[name] = data
}

func (s *factStore) importPackage(analyzer string, pkg *types.Package, ptr analysis.Fact) bool {
	if pkg == nil {
		return false
	}
	name := factTypeName(ptr)
	s.mu.RLock()
	data, found := s.pkgs[analyzer][pkg.Path()][name]
	s.mu.RUnlock()
	if !found {
		return false
	}
	return json.Unmarshal(data, ptr) == nil
}

func (s *factStore) snapshot(pkgPath string, analyzers []*analysis.Analyzer) (pkgObjectFacts, pkgPackageFacts) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var objs pkgObjectFacts
	var pkgs pkgPackageFacts
	for _, a := range analyzers {
		if byObj := s.objs[a.Name][pkgPath]; len(byObj) > 0 {
			if objs == nil {
				objs = pkgObjectFacts{}
			}
			copied := map[string]map[string]json.RawMessage{}
			for k, byType := range byObj {
				inner := map[string]json.RawMessage{}
				for t, raw := range byType {
					inner[t] = raw
				}
				copied[k] = inner
			}
			objs[a.Name] = copied
		}
		if byType := s.pkgs[a.Name][pkgPath]; len(byType) > 0 {
			if pkgs == nil {
				pkgs = pkgPackageFacts{}
			}
			inner := map[string]json.RawMessage{}
			for t, raw := range byType {
				inner[t] = raw
			}
			pkgs[a.Name] = inner
		}
	}
	return objs, pkgs
}

func (s *factStore) load(pkgPath string, objs pkgObjectFacts, pkgs pkgPackageFacts) {
	if len(objs) == 0 && len(pkgs) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for analyzer, byObj := range objs {
		if s.objs[analyzer] == nil {
			s.objs[analyzer] = map[string]map[string]map[string]json.RawMessage{}
		}
		s.objs[analyzer][pkgPath] = byObj
	}
	for analyzer, byType := range pkgs {
		if s.pkgs[analyzer] == nil {
			s.pkgs[analyzer] = map[string]map[string]json.RawMessage{}
		}
		s.pkgs[analyzer][pkgPath] = byType
	}
}

func (s *factStore) allObjectFacts(analyzer string, pkg *types.Package, typesByName map[string]reflect.Type) []analysis.ObjectFact {
	if pkg == nil {
		return nil
	}
	var out []analysis.ObjectFact
	for _, name := range pkg.Scope().Names() {
		obj := pkg.Scope().Lookup(name)
		out = append(out, s.decodeObjectFacts(analyzer, obj, typesByName)...)
		tn, ok := obj.(*types.TypeName)
		if !ok {
			continue
		}
		named, ok := tn.Type().(*types.Named)
		if !ok {
			continue
		}
		for m := range named.Methods() {
			out = append(out, s.decodeObjectFacts(analyzer, m, typesByName)...)
		}
	}
	return out
}

func (s *factStore) decodeObjectFacts(analyzer string, obj types.Object, typesByName map[string]reflect.Type) []analysis.ObjectFact {
	pkgPath, key, ok := objectKey(obj)
	if !ok {
		return nil
	}
	s.mu.RLock()
	byType := s.objs[analyzer][pkgPath][key]
	s.mu.RUnlock()
	var out []analysis.ObjectFact
	for name, raw := range byType {
		rt, ok := typesByName[name]
		if !ok {
			continue
		}
		val := reflect.New(rt).Interface().(analysis.Fact)
		if json.Unmarshal(raw, val) == nil {
			out = append(out, analysis.ObjectFact{Object: obj, Fact: val})
		}
	}
	return out
}

func (s *factStore) allPackageFacts(analyzer string, pkg *types.Package, typesByName map[string]reflect.Type) []analysis.PackageFact {
	if pkg == nil {
		return nil
	}
	s.mu.RLock()
	byType := s.pkgs[analyzer][pkg.Path()]
	s.mu.RUnlock()
	var out []analysis.PackageFact
	for name, raw := range byType {
		rt, ok := typesByName[name]
		if !ok {
			continue
		}
		val := reflect.New(rt).Interface().(analysis.Fact)
		if json.Unmarshal(raw, val) == nil {
			out = append(out, analysis.PackageFact{Package: pkg, Fact: val})
		}
	}
	return out
}

func collectFactAnalyzers(roots []*analysis.Analyzer) ([]*analysis.Analyzer, map[*analysis.Analyzer]map[string]reflect.Type) {
	seen := map[*analysis.Analyzer]bool{}
	var list []*analysis.Analyzer
	typesByAnalyzer := map[*analysis.Analyzer]map[string]reflect.Type{}
	var walk func(*analysis.Analyzer)
	walk = func(a *analysis.Analyzer) {
		if seen[a] {
			return
		}
		seen[a] = true
		for _, req := range a.Requires {
			walk(req)
		}
		if len(a.FactTypes) == 0 {
			return
		}
		list = append(list, a)
		m := map[string]reflect.Type{}
		for _, f := range a.FactTypes {
			t := reflect.TypeOf(f)
			if t.Kind() == reflect.Pointer {
				t = t.Elem()
			}
			m[factTypeName(f)] = t
		}
		typesByAnalyzer[a] = m
	}
	for _, r := range roots {
		walk(r)
	}
	return list, typesByAnalyzer
}

func topoWaves(units []*unit) [][]*unit {
	if len(units) == 0 {
		return nil
	}
	byPath := map[string][]*unit{}
	for _, u := range units {
		byPath[u.pkg.PkgPath] = append(byPath[u.pkg.PkgPath], u)
	}
	deps := make([]map[*unit]bool, len(units))
	rdeps := map[*unit][]*unit{}
	indeg := make([]int, len(units))
	index := map[*unit]int{}
	for i, u := range units {
		index[u] = i
		deps[i] = map[*unit]bool{}
	}
	for i, u := range units {
		for impPath := range u.pkg.Imports {
			for _, dep := range byPath[impPath] {
				if dep == u || deps[i][dep] {
					continue
				}
				deps[i][dep] = true
				indeg[i]++
				rdeps[dep] = append(rdeps[dep], u)
			}
		}
	}
	var ready []*unit
	for i, u := range units {
		if indeg[i] == 0 {
			ready = append(ready, u)
		}
	}
	var waves [][]*unit
	placed := 0
	for len(ready) > 0 {
		waves = append(waves, ready)
		placed += len(ready)
		var next []*unit
		for _, u := range ready {
			for _, child := range rdeps[u] {
				ci := index[child]
				indeg[ci]--
				if indeg[ci] == 0 {
					next = append(next, child)
				}
			}
		}
		ready = next
	}
	if placed < len(units) {
		var rem []*unit
		for i, u := range units {
			if indeg[i] > 0 {
				rem = append(rem, u)
			}
		}
		waves = append(waves, rem)
	}
	return waves
}

package project

import (
	"strings"
)

// Area is the part of a service a package belongs to.
type Area string

// Areas of a service, from its import path relative to the module.
const (
	AreaExternal Area = "external"
	AreaBusiness Area = "business"
	AreaPkg      Area = "pkg"
	AreaCmd      Area = "cmd"
	AreaGen      Area = "gen"
	AreaOther    Area = "other"
)

// Layer is the architectural layer of a business package.
type Layer string

// Layers of a bounded context; LayerUnknown is a package outside the conventional layout.
const (
	LayerNone           Layer = ""
	LayerRoot           Layer = "root"
	LayerDomain         Layer = "domain"
	LayerApplication    Layer = "application"
	LayerInfrastructure Layer = "infrastructure"
	LayerTransport      Layer = "transport"
	LayerUnknown        Layer = "unknown"
)

// BusinessDir is the module-relative directory that holds the bounded contexts.
const BusinessDir = "internal/business"

// ContextDir returns the module-relative directory of the bounded context name.
func ContextDir(name string) string {
	return BusinessDir + "/" + name
}

// Role locates a package in the service layout.
type Role struct {
	Area    Area
	Context string
	Layer   Layer
	Sub     string
}

var conventionalSubs = map[Layer][]string{
	LayerRoot:           {""},
	LayerDomain:         {""},
	LayerApplication:    {"", "query", "task", "eventhandler"},
	LayerInfrastructure: {"", "publication"},
	LayerTransport:      {"connectrpc", "messagehandler", "taskhandler"},
}

// Classify returns the role of the package at importPath in the service with the given module path.
func Classify(module, importPath string) Role {
	importPath = strings.TrimSuffix(importPath, "_test")
	rel, ok := relative(module, importPath)
	if !ok {
		return Role{Area: AreaExternal}
	}
	first, rest, _ := strings.Cut(rel, "/")
	switch {
	case first == "cmd":
		return Role{Area: AreaCmd, Sub: rest}
	case first == "gen":
		return Role{Area: AreaGen, Sub: rest}
	case rel == "internal/pkg" || strings.HasPrefix(rel, "internal/pkg/"):
		return Role{Area: AreaPkg, Sub: strings.TrimPrefix(strings.TrimPrefix(rel, "internal/pkg"), "/")}
	case rel == BusinessDir || strings.HasPrefix(rel, BusinessDir+"/"):
		return classifyBusiness(strings.TrimPrefix(strings.TrimPrefix(rel, BusinessDir), "/"))
	}
	return Role{Area: AreaOther, Sub: rel}
}

func relative(module, importPath string) (string, bool) {
	if importPath == module {
		return "", true
	}
	rel, ok := strings.CutPrefix(importPath, module+"/")
	return rel, ok
}

func classifyBusiness(rel string) Role {
	if rel == "" {
		return Role{Area: AreaBusiness}
	}
	ctx, rest, _ := strings.Cut(rel, "/")
	role := Role{Area: AreaBusiness, Context: ctx, Layer: LayerRoot}
	if rest == "" {
		return role
	}
	layer, sub, _ := strings.Cut(rest, "/")
	role.Sub = sub
	switch Layer(layer) {
	case LayerDomain, LayerApplication, LayerInfrastructure, LayerTransport:
		role.Layer = Layer(layer)
	default:
		role.Layer, role.Sub = LayerUnknown, rest
	}
	return role
}

// Conventional reports whether a business package is one of the layer packages a context may contain.
func (r Role) Conventional() bool {
	if r.Area != AreaBusiness {
		return true
	}
	for _, sub := range conventionalSubs[r.Layer] {
		if r.Sub == sub {
			return true
		}
	}
	return false
}

package add

import (
	"context"
	"fmt"
	"path"
	"strconv"

	"github.com/go-jimu/jimu/internal/contract"
	"github.com/go-jimu/jimu/internal/plan"
	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/render"
	"github.com/go-jimu/jimu/internal/skeleton"
	"github.com/go-jimu/jimu/internal/usage"
)

// Data is what the context layers' templates see.
type Data struct {
	names
	Module string
	// Contract is the service the handler serves.
	Contract contract.Contract
	// Message is the local contract's message package; empty for an external contract.
	Message contract.Import
	// ConnectImport and MessageImport are import specs for Contract.Connect and Message.Path.
	ConnectImport string
	MessageImport string
}

// Plan validates req against the service in req.Dir and computes every change add makes, without writing anything.
func Plan(ctx context.Context, req Request, tools Tools) (Context, error) {
	n, err := newNames(req.Name, req.Aggregate)
	if err != nil {
		return Context{}, err
	}
	svc, err := readService(req.Dir)
	if err != nil {
		return Context{}, err
	}
	ent, schemaPath, err := locate(req, svc.module)
	if err != nil {
		return Context{}, err
	}
	local := req.Contract == ""
	if err := checkFree(req.Dir, n.Name, local); err != nil {
		return Context{}, err
	}
	if svc.connect == "" {
		return Context{}, usage.Wrap(fmt.Errorf("go.mod requires no %s module; the context serves ConnectRPC, so require it first with go get %s/v2", connectModule, connectModule))
	}
	if err := checkClean(ctx, req.Dir, tools.Git, []string{ent.path, schemaPath, "go.mod", "go.sum"}); err != nil {
		return Context{}, err
	}
	data := Data{names: n, Module: svc.module}
	layers := []string{skeleton.Context}
	if local {
		if err := checkBuf(ctx, req.Dir, tools.Buf); err != nil {
			return Context{}, err
		}
		if err := checkBufGen(req.Dir, n.Name); err != nil {
			return Context{}, err
		}
		data.Message = contract.Import{Alias: n.Name + "v1", Path: svc.module + "/gen/" + n.Name + "/private/v1"}
		data.Contract = contract.Contract{
			Connect:      data.Message.Path + "/" + n.Name + "v1connect",
			ConnectAlias: n.Name + "v1connect",
			Service:      n.Aggregate + "Service",
		}
		data.MessageImport = importSpec(data.Message.Alias, data.Message.Path)
		layers = append(layers, skeleton.ContextLocal)
	} else {
		data.Contract, err = tools.Contract(ctx, contract.Request{
			Dir: req.Dir, ImportPath: req.Contract, Service: req.Service, Runtime: svc.connect,
			Reserved: []string{"application", "query", "infrastructure", "fx", "sharedconnectrpc", n.Name + "connectrpc"},
		})
		if err != nil {
			return Context{}, err
		}
		layers = append(layers, skeleton.ContextExternal)
	}
	data.ConnectImport = importSpec(data.Contract.ConnectAlias, data.Contract.Connect)
	return assemble(req, svc, ent, schemaPath, data, layers, local)
}

func locate(req Request, module string) (entry, string, error) {
	ent, err := locateEntry(req.Dir, req.Cmd, module)
	if err != nil {
		return entry{}, "", err
	}
	schemaPath, err := locateSchema(req.Dir, req.DB)
	return ent, schemaPath, err
}

func locateEntry(dir, cmd, module string) (entry, error) {
	entries, err := subdirs(dir, "cmd", "*.go")
	if err != nil {
		return entry{}, err
	}
	entryName, err := choice{kind: "entry", kinds: "entries", parent: "cmd", holds: "Go files", flag: "--cmd"}.pick(cmd, entries)
	if err != nil {
		return entry{}, err
	}
	return findEntry(dir, "cmd/"+entryName, module)
}

func locateSchema(dir, db string) (string, error) {
	databases, err := subdirs(dir, "migrations", "schema.sql")
	if err != nil {
		return "", err
	}
	name, err := choice{kind: "database", kinds: "databases", parent: "migrations", holds: "schema.sql", flag: "--db"}.pick(db, databases)
	if err != nil {
		return "", err
	}
	return "migrations/" + name + "/schema.sql", nil
}

func checkFree(dir, name string, local bool) error {
	taken := []string{project.ContextDir(name)}
	if local {
		taken = append(taken, "proto/"+name, "gen/"+name)
	}
	for _, p := range taken {
		if exists(dir, p) {
			return usage.Wrap(fmt.Errorf("%s exists; add writes a new context and never overwrites, so pick another name", p))
		}
	}
	return nil
}

func assemble(req Request, svc service, ent entry, schemaPath string, data Data, layers []string, local bool) (Context, error) {
	files, err := render.Render(skeleton.FS, layers, data)
	if err != nil {
		return Context{}, err
	}
	if local {
		bufFiles, err := render.Render(skeleton.FS, []string{skeleton.Buf}, data)
		if err != nil {
			return Context{}, err
		}
		for _, f := range bufFiles {
			if !exists(req.Dir, f.Path) {
				files = append(files, f)
			}
		}
	}
	c := Context{Dir: req.Dir, Name: data.Name, Plan: plan.Plan{Preserve: []string{"go.mod", "go.sum"}}}
	for _, f := range files {
		if exists(req.Dir, f.Path) {
			return Context{}, usage.Wrap(fmt.Errorf("%s exists; add never overwrites, so move it away or pick another name", f.Path))
		}
		c.Plan.Files = append(c.Plan.Files, plan.File{Path: f.Path, Data: f.Data})
	}
	contextPath := svc.module + "/" + project.ContextDir(data.Name)
	mainSrc, err := ent.insertModule(contextPath, data.Name)
	if err != nil {
		return Context{}, err
	}
	schema, patch, err := tableChange(req.Dir, schemaPath, data)
	if err != nil {
		return Context{}, err
	}
	c.Plan.Files = append(c.Plan.Files, patch)
	c.Plan.Edits = []plan.File{{Path: ent.path, Data: mainSrc}, {Path: schemaPath, Data: schema}}
	if local {
		c.Generate = "proto/" + data.Name
		c.Plan.Dirs = []string{"gen/" + data.Name}
	}
	c.Get = gets(svc, requires)
	c.Build = []string{"./" + path.Dir(ent.path), "./" + project.ContextDir(data.Name) + "/..."}
	c.Fill = fill(data, schemaPath, patch.Path, local)
	return c, nil
}

func gets(svc service, wanted []requirement) []string {
	var queries []string
	for _, r := range wanted {
		current, ok := svc.require[r.path]
		switch {
		case !ok:
			queries = append(queries, r.path+"@"+r.version)
		case current.Indirect:
			queries = append(queries, r.path+"@"+current.Version)
		}
	}
	return queries
}

func fill(data Data, schemaPath, patchPath string, local bool) []string {
	base := project.ContextDir(data.Name)
	places := []string{
		base + "/domain/" + data.Name + ".go: the " + data.Aggregate + "'s fields, invariants and behavior, each change recording a Domain Event",
		schemaPath + " and " + patchPath + ": the `" + data.Name + "` table's columns, the same in both and matching " + base + "/infrastructure/do.go",
	}
	if local {
		return append(places, "proto/"+data.Name+"/private/v1/"+data.Name+"_api.proto: the RPCs and messages of "+data.Contract.Service+", then make generate")
	}
	return append(places, base+"/transport/connectrpc/handler.go: each "+data.Contract.Service+" method delegates to one use case")
}

func importSpec(alias, importPath string) string {
	if alias == path.Base(importPath) {
		return strconv.Quote(importPath)
	}
	return alias + " " + strconv.Quote(importPath)
}

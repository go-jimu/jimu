package add

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/go-jimu/jimu/internal/plan"
	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/render"
	"github.com/go-jimu/jimu/internal/skeleton"
	"github.com/go-jimu/jimu/internal/usage"
)

// CapabilityRequest is one run of add capability.
type CapabilityRequest struct {
	// Dir is the service's module root.
	Dir        string
	Capability string
	// Context is the bounded context the guide is for; empty asks for no guide.
	Context string
	Cmd     string
}

// Capability is a planned capability: every file change, the commands that complete and verify it, and the guide for the context.
type Capability struct {
	Dir     string
	Name    string
	Context string
	// Added are the capabilities the run adds, the named one and those it implies that the service lacks; empty when the service has them all.
	Added []string
	Plan  plan.Plan
	// Get are the go get queries that require the capabilities' modules.
	Get []string
	// Build are the packages built to verify the capabilities.
	Build []string
	// Fill are the places the service's own values are written next.
	Fill []string
	// Guide is how Context uses the capability, as Markdown; empty without a Context.
	Guide string
}

// capabilityData is what a capability layer's files and slots see: .Module and .Name of package create's Data.
type capabilityData struct {
	Module string
	Name   string
}

// guideData is what a capability's guide sees: the service's module, the context's name and its directory.
type guideData struct {
	Module string
	Name   string
	Dir    string
}

// fills are the places a capability leaves for the service to complete, each a format taking the path of defaults.yml.
var fills = map[string]string{
	"messaging": "%s: kafka.topics, one topic per Integration Message kind a Message Handler binds with message.Bind, in place of the placeholder",
}

// Modified returns the existing files a run changes.
func (c Capability) Modified() []string {
	var files []string
	for _, e := range c.Plan.Edits {
		files = append(files, e.Path)
	}
	if len(c.Get) > 0 {
		files = append(files, c.Plan.Preserve...)
	}
	return files
}

// Next returns the commands that follow a successful add capability.
func (c Capability) Next() []string {
	var next []string
	if len(c.Added) > 0 {
		next = append(next, "make verify")
	}
	if c.Context == "" {
		next = append(next, "go tool jimu add capability "+c.Name+" --context <name>")
	}
	return next
}

// PlanCapability validates req against the service in req.Dir, computes every change that brings the capabilities it lacks and renders the guide for req.Context, without writing anything.
func PlanCapability(ctx context.Context, req CapabilityRequest, tools Tools) (Capability, error) {
	resolved, err := skeleton.Resolve([]string{req.Capability})
	if err != nil {
		return Capability{}, usage.Wrap(err)
	}
	svc, err := readService(req.Dir)
	if err != nil {
		return Capability{}, err
	}
	c := Capability{Dir: req.Dir, Name: req.Capability, Context: req.Context}
	if req.Context != "" {
		if c.Guide, err = guide(req, svc.module); err != nil {
			return Capability{}, err
		}
	}
	var missing []skeleton.Capability
	for _, name := range resolved {
		if layer, _ := skeleton.Lookup(name); !exists(req.Dir, "internal/pkg/runtime/"+layer.Package) {
			missing = append(missing, layer)
		}
	}
	if len(missing) == 0 {
		return c, nil
	}
	return c.plan(ctx, req, svc, missing, tools)
}

// WriteCapability applies c, requires and builds it, and restores the service byte for byte when any step fails.
func WriteCapability(ctx context.Context, c Capability, tools Tools) error {
	if len(c.Added) == 0 {
		return nil
	}
	return write(c.Dir, c.Plan, func() error {
		if len(c.Get) > 0 {
			if err := tools.Go.Get(ctx, c.Dir, c.Get...); err != nil {
				return err
			}
		}
		return tools.Go.BuildPackages(ctx, c.Dir, c.Build...)
	})
}

func guide(req CapabilityRequest, module string) (string, error) {
	dir := project.ContextDir(req.Context)
	if !namePattern.MatchString(req.Context) || !exists(req.Dir, dir) {
		contexts, err := subdirs(req.Dir, path.Dir(dir), "*.go")
		if err != nil {
			return "", err
		}
		if len(contexts) == 0 {
			return "", usage.Wrap(fmt.Errorf("the service has no context %s; create it first with jimu add context %s", req.Context, req.Context))
		}
		return "", usage.Wrap(fmt.Errorf("the service has no context %s; pass one of %s with --context, or create it first with jimu add context", req.Context, strings.Join(contexts, ", ")))
	}
	text, err := render.Text(skeleton.FS, skeleton.Guide(req.Capability), guideData{Module: module, Name: req.Context, Dir: dir})
	return string(text), err
}

// layerText is what the missing capabilities add to the files of the service, slot by slot.
type layerText struct {
	imports  []string
	modules  []string
	fields   strings.Builder
	defaults strings.Builder
	requires []requirement
	tables   []tables
}

func (c Capability) plan(ctx context.Context, req CapabilityRequest, svc service, missing []skeleton.Capability, tools Tools) (Capability, error) {
	ent, err := locateEntry(req.Dir, req.Cmd, svc.module)
	if err != nil {
		return Capability{}, err
	}
	database, err := svc.requireDatabase()
	if err != nil {
		return Capability{}, err
	}
	defaultsPath := "configs/" + path.Base(path.Dir(ent.path)) + "/defaults.yml"
	data := capabilityData{Module: svc.module, Name: skeleton.ServiceName(svc.module)}
	var text layerText
	for _, layer := range missing {
		files, err := render.Files(skeleton.FS, layer.Name, string(database), data)
		if err != nil {
			return Capability{}, err
		}
		for _, f := range files {
			if exists(req.Dir, f.Path) {
				return Capability{}, usage.Wrap(fmt.Errorf("%s exists; add never overwrites, so move it away first", f.Path))
			}
			c.Plan.Files = append(c.Plan.Files, plan.File{Path: f.Path, Data: f.Data})
		}
		if err := text.read(layer.Name, database, data); err != nil {
			return Capability{}, err
		}
		c.Added = append(c.Added, layer.Name)
		if format, ok := fills[layer.Name]; ok {
			c.Fill = append(c.Fill, fmt.Sprintf(format, defaultsPath))
		}
	}
	touched := []string{ent.path, defaultsPath, "go.mod", "go.sum"}
	schemaPath := ""
	if len(text.tables) > 0 {
		if schemaPath, err = schemaOf(req.Dir, database); err != nil {
			return Capability{}, err
		}
		touched = append(touched, schemaPath)
	}
	if err := checkClean(ctx, req.Dir, tools.Git, touched); err != nil {
		return Capability{}, err
	}
	mainSrc, err := ent.compose(text.imports, text.modules, text.fields.String())
	if err != nil {
		return Capability{}, err
	}
	defaults, err := appendDefaults(req.Dir, defaultsPath, text.defaults.String())
	if err != nil {
		return Capability{}, err
	}
	c.Plan.Edits = []plan.File{{Path: ent.path, Data: mainSrc}, {Path: defaultsPath, Data: defaults}}
	if schemaPath != "" {
		schema, patches, err := capabilityTables(req.Dir, schemaPath, text.tables, data)
		if err != nil {
			return Capability{}, err
		}
		c.Plan.Files = append(c.Plan.Files, patches...)
		c.Plan.Edits = append(c.Plan.Edits, plan.File{Path: schemaPath, Data: schema})
	}
	c.Plan.Preserve = []string{"go.mod", "go.sum"}
	c.Get = gets(svc, text.requires)
	c.Build = []string{"./" + path.Dir(ent.path), "./internal/pkg/runtime/..."}
	return c, nil
}

// read adds the slots of the capability layer on database to t.
func (t *layerText) read(layer string, database project.Database, data capabilityData) error {
	slot := func(name string) (string, error) {
		template, ok := skeleton.Slot(layer, name, database)
		if !ok {
			return "", nil
		}
		text, err := render.Text(skeleton.FS, template, data)
		return string(text), err
	}
	imports, err := slot(skeleton.SlotImport)
	if err != nil {
		return err
	}
	for _, line := range strings.Fields(imports) {
		importPath, err := strconv.Unquote(line)
		if err != nil {
			return fmt.Errorf("%s slot of %s: %s is no import path: %w", skeleton.SlotImport, layer, line, err)
		}
		t.imports = append(t.imports, importPath)
	}
	modules, err := slot(skeleton.SlotModule)
	if err != nil {
		return err
	}
	for _, line := range strings.Fields(modules) {
		t.modules = append(t.modules, strings.TrimSuffix(line, ","))
	}
	fields, err := slot(skeleton.SlotOption)
	if err != nil {
		return err
	}
	t.fields.WriteString(fields)
	defaults, err := slot(skeleton.SlotDefaults)
	if err != nil {
		return err
	}
	t.defaults.WriteString(defaults)
	requires, err := slot(skeleton.SlotRequire)
	if err != nil {
		return err
	}
	for _, line := range strings.Split(strings.TrimSpace(requires), "\n") {
		if fields := strings.Fields(line); len(fields) == 2 {
			t.requires = append(t.requires, requirement{path: fields[0], version: fields[1]})
		}
	}
	schema, err := slot(skeleton.SlotSchema)
	if err != nil {
		return err
	}
	if schema != "" {
		t.tables = append(t.tables, tables{capability: layer, sql: schema})
	}
	return nil
}

// appendDefaults returns the entry's defaults.yml with the capabilities' sections appended.
func appendDefaults(dir, defaultsPath, sections string) ([]byte, error) {
	src, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(defaultsPath))) //nolint:gosec // defaults.yml of the service add runs in.
	if errors.Is(err, fs.ErrNotExist) {
		return nil, usage.Wrap(fmt.Errorf("%s does not exist; the entry loads its configuration from it, and the capability's section goes there, so restore it or pass another entry with --cmd", defaultsPath))
	}
	if err != nil {
		return nil, err
	}
	present, err := sectionNames(src)
	if err != nil {
		return nil, usage.Wrap(fmt.Errorf("%s: %w", defaultsPath, err))
	}
	added, err := sectionNames([]byte(sections))
	if err != nil {
		return nil, fmt.Errorf("the capability's defaults: %w", err)
	}
	for name := range added {
		if present[name] {
			return nil, usage.Wrap(fmt.Errorf("%s already has the section %s, which the capability adds, while the service lacks the capability's package; remove the section, then add the capability again", defaultsPath, name))
		}
	}
	return append(newlineTerminated(src), sections...), nil
}

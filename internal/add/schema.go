package add

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/go-jimu/jimu/internal/plan"
	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/render"
	"github.com/go-jimu/jimu/internal/skeleton"
	"github.com/go-jimu/jimu/internal/usage"
)

var patchNumber = regexp.MustCompile(`^([0-9]+)_.*\.sql$`)

// tableChange returns schema.sql with the context's table appended and the new patch in patches/ that creates the table.
func tableChange(dir string, database project.Database, schemaPath string, data Data) ([]byte, plan.File, error) {
	src, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(schemaPath))) //nolint:gosec // schema.sql of the service add runs in.
	if err != nil {
		return nil, plan.File{}, err
	}
	table := regexp.MustCompile("(?i)CREATE\\s+TABLE\\s+(IF\\s+NOT\\s+EXISTS\\s+)?[`\"]?" + regexp.QuoteMeta(data.Name) + "[`\"]?\\s*\\(")
	if table.Match(src) {
		return nil, plan.File{}, usage.Wrap(fmt.Errorf("%s already creates the table %s, which the context would own; pick another name", schemaPath, data.Name))
	}
	text, err := render.Text(skeleton.FS, skeleton.Table(database), data)
	if err != nil {
		return nil, plan.File{}, err
	}
	create := bytes.Index(text, []byte("CREATE TABLE"))
	if create < 0 {
		return nil, plan.File{}, fmt.Errorf("%s holds no CREATE TABLE for the patch", skeleton.Table(database))
	}
	header, err := render.Text(skeleton.FS, skeleton.Patch(database), data)
	if err != nil {
		return nil, plan.File{}, err
	}
	patchDir := path.Join(path.Dir(schemaPath), "patches")
	number, err := nextPatchNumber(filepath.Join(dir, filepath.FromSlash(patchDir)))
	if err != nil {
		return nil, plan.File{}, err
	}
	patch := plan.File{
		Path: fmt.Sprintf("%s/%04d_create_%s.sql", patchDir, number, data.Name),
		Data: append(header, text[create:]...),
	}
	return append(newlineTerminated(src), text...), patch, nil
}

// tables are the CREATE TABLE statements one capability adds to schema.sql, opening with a blank line and its "-- Owner:" comment.
type tables struct {
	capability string
	sql        string
}

var createTable = regexp.MustCompile("(?i)CREATE\\s+TABLE\\s+(?:IF\\s+NOT\\s+EXISTS\\s+)?[`\"]?([A-Za-z0-9_]+)[`\"]?")

// capabilityTables returns schema.sql with every capability's tables appended and one new patch per capability that creates them.
func capabilityTables(dir, schemaPath string, added []tables, data capabilityData) ([]byte, []plan.File, error) {
	src, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(schemaPath))) //nolint:gosec // schema.sql of the service add runs in.
	if err != nil {
		return nil, nil, err
	}
	present := map[string]bool{}
	for _, m := range createTable.FindAllSubmatch(src, -1) {
		present[string(m[1])] = true
	}
	patchDir := path.Join(path.Dir(schemaPath), "patches")
	number, err := nextPatchNumber(filepath.Join(dir, filepath.FromSlash(patchDir)))
	if err != nil {
		return nil, nil, err
	}
	schema := newlineTerminated(src)
	var patches []plan.File
	for i, t := range added {
		for _, m := range createTable.FindAllStringSubmatch(t.sql, -1) {
			if present[m[1]] {
				return nil, nil, usage.Wrap(fmt.Errorf("%s already creates the table %s, which %s adds, while the service lacks the capability's package; drop the table with a patch, then add the capability again", schemaPath, m[1], t.capability))
			}
		}
		create := strings.Index(t.sql, "CREATE TABLE")
		if create < 0 {
			return nil, nil, fmt.Errorf("the %s slot of %s holds no CREATE TABLE for the patch", skeleton.SlotSchema, t.capability)
		}
		header, err := render.Text(skeleton.FS, skeleton.CapabilityPatch(t.capability), data)
		if err != nil {
			return nil, nil, err
		}
		patches = append(patches, plan.File{
			Path: fmt.Sprintf("%s/%04d_add_%s.sql", patchDir, number+i, t.capability),
			Data: append(header, t.sql[create:]...),
		})
		schema = append(schema, t.sql...)
	}
	return schema, patches, nil
}

func newlineTerminated(src []byte) []byte {
	out := bytes.Clone(src)
	if len(out) > 0 && out[len(out)-1] != '\n' {
		out = append(out, '\n')
	}
	return out
}

// nextPatchNumber returns one more than the highest number that prefixes a patch in dir, or 1 when dir holds none.
func nextPatchNumber(dir string) (int, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return 1, nil
	}
	if err != nil {
		return 0, err
	}
	highest := 0
	for _, e := range entries {
		m := patchNumber.FindStringSubmatch(e.Name())
		if m == nil || e.IsDir() {
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err != nil {
			return 0, fmt.Errorf("patch %s: %w", e.Name(), err)
		}
		highest = max(highest, n)
	}
	return highest + 1, nil
}

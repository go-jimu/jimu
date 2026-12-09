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

	"github.com/go-jimu/jimu/internal/plan"
	"github.com/go-jimu/jimu/internal/render"
	"github.com/go-jimu/jimu/internal/skeleton"
	"github.com/go-jimu/jimu/internal/usage"
)

var patchNumber = regexp.MustCompile(`^([0-9]+)_.*\.sql$`)

// tableChange returns schema.sql with the context's table appended and the new patch in patches/ that creates the table.
func tableChange(dir, schemaPath string, data Data) ([]byte, plan.File, error) {
	src, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(schemaPath))) //nolint:gosec // schema.sql of the service add runs in.
	if err != nil {
		return nil, plan.File{}, err
	}
	table := regexp.MustCompile("(?i)CREATE\\s+TABLE\\s+(IF\\s+NOT\\s+EXISTS\\s+)?`?" + regexp.QuoteMeta(data.Name) + "`?\\s*\\(")
	if table.Match(src) {
		return nil, plan.File{}, usage.Wrap(fmt.Errorf("%s already creates the table %s, which the context would own; pick another name", schemaPath, data.Name))
	}
	text, err := render.Text(skeleton.FS, skeleton.Table, data)
	if err != nil {
		return nil, plan.File{}, err
	}
	if !bytes.Contains(text, []byte("CREATE TABLE")) {
		return nil, plan.File{}, fmt.Errorf("%s holds no CREATE TABLE for the patch", skeleton.Table)
	}
	header, err := render.Text(skeleton.FS, skeleton.Patch, data)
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
		Data: append(header, text[bytes.Index(text, []byte("CREATE TABLE")):]...),
	}
	schema := bytes.Clone(src)
	if len(schema) > 0 && schema[len(schema)-1] != '\n' {
		schema = append(schema, '\n')
	}
	return append(schema, text...), patch, nil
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

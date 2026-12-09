package lint

import (
	"bytes"
	"fmt"
	"go/token"
	"os"
	"path/filepath"
	"sort"

	"golang.org/x/tools/go/analysis"
)

// edit is one replacement of the byte range [start, end) of a file.
type edit struct {
	file       string
	start, end int
	text       []byte
}

func fixEdits(fset *token.FileSet, fixes []analysis.SuggestedFix) []edit {
	if len(fixes) == 0 {
		return nil
	}
	var out []edit
	for _, te := range fixes[0].TextEdits {
		end := te.End
		if !end.IsValid() {
			end = te.Pos
		}
		from, to := fset.Position(te.Pos), fset.Position(end)
		if from.Filename == "" || from.Filename != to.Filename {
			return nil
		}
		out = append(out, edit{file: from.Filename, start: from.Offset, end: to.Offset, text: te.NewText})
	}
	return out
}

func applyFixes(diags []Diagnostic) (int, error) {
	byFile := map[string][]edit{}
	fixed := 0
	for _, d := range diags {
		if len(d.edits) == 0 {
			continue
		}
		fixed++
		for _, e := range d.edits {
			byFile[e.file] = append(byFile[e.file], e)
		}
	}
	files := make([]string, 0, len(byFile))
	for f := range byFile {
		files = append(files, f)
	}
	sort.Strings(files)
	for _, file := range files {
		if err := rewrite(file, byFile[file]); err != nil {
			return 0, err
		}
	}
	return fixed, nil
}

func rewrite(file string, edits []edit) error {
	info, err := os.Stat(file)
	if err != nil {
		return fmt.Errorf("fix %s: %w", file, err)
	}
	src, err := os.ReadFile(file)
	if err != nil {
		return fmt.Errorf("fix %s: %w", file, err)
	}
	sort.SliceStable(edits, func(i, j int) bool { return edits[i].start < edits[j].start })
	var out bytes.Buffer
	last := 0
	for _, e := range edits {
		if e.start < last || e.end > len(src) {
			continue
		}
		out.Write(src[last:e.start])
		out.Write(e.text)
		last = e.end
	}
	out.Write(src[last:])
	tmp, err := os.CreateTemp(filepath.Dir(file), ".jimu-fix-*")
	if err != nil {
		return fmt.Errorf("fix %s: %w", file, err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(out.Bytes()); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("fix %s: %w", file, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("fix %s: %w", file, err)
	}
	if err := os.Chmod(tmp.Name(), info.Mode().Perm()); err != nil {
		return fmt.Errorf("fix %s: %w", file, err)
	}
	if err := os.Rename(tmp.Name(), file); err != nil {
		return fmt.Errorf("fix %s: %w", file, err)
	}
	return nil
}

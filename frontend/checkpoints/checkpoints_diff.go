package checkpoints

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"

	udiff "github.com/aymanbagabas/go-udiff"

	"github.com/8-six/pig-crush/frontend/style"
)

// Diffing reports whether the diff page of one file shows.
func (v *View) Diffing() bool { return v.depth.Level() > 1 }

// DiffTarget is the focused file of the file list, for the diff page.
func (v *View) DiffTarget() (File, bool) {
	cp, _, ok := v.Data.ByID(v.focus)
	if !v.Detailed() || v.Diffing() || !ok || v.file < 0 || v.file >= len(cp.Files) {
		return File{}, false
	}

	return cp.Files[v.file], true
}

// ShowDiff opens the diff page of the focused file with the lines [ReadDiff] made.
func (v *View) ShowDiff(path string, lines []string) {
	v.diff, v.diffPath = lines, path
	v.Rewind()
	v.depth.Push()
}

// ClickFile focuses the file at index on the file list and reports whether there is one, to open its diff.
func (v *View) ClickFile(index int) bool {
	cp, _, ok := v.Data.ByID(v.focus)
	if !v.Detailed() || v.Diffing() || !ok || index < 0 || index >= len(cp.Files) {
		return false
	}

	v.file = index

	return true
}

// diffReadLimit is the largest kept content the diff page reads, in bytes.
const diffReadLimit = 1 << 20

// The lines the diff page shows instead of a diff.
const (
	noDiffIncomplete = "The content the agent left was not recorded, so there is nothing to compare."
	noDiffBinary     = "Binary file: no text diff."
	noDiffSame       = "No changes."
)

// errTooLarge reports kept content larger than diffReadLimit.
var errTooLarge = errors.New("too large to diff")

// ReadDiff is the unified diff of what the prompt did to f, from the kept contents, one line per element. A file that
// cannot be compared as text gives a line that says why; a kept content that cannot be read gives an error.
func ReadDiff(f File) ([]string, error) {
	if f.Incomplete {
		return []string{noDiffIncomplete}, nil
	}

	before, err := readKept(f.Before)
	if err != nil {
		return nil, err
	}

	after, err := readKept(f.After)
	if err != nil {
		return nil, err
	}

	if bytes.IndexByte(before, 0) >= 0 || bytes.IndexByte(after, 0) >= 0 {
		return []string{noDiffBinary}, nil
	}

	text := udiff.Unified("a/"+f.Path, "b/"+f.Path, string(before), string(after))
	if text == "" {
		return []string{noDiffSame}, nil
	}

	return strings.Split(strings.TrimRight(text, "\n"), "\n"), nil
}

// readKept reads the kept content at path; no path is a file that did not exist, so it is empty.
func readKept(path string) ([]byte, error) {
	if path == "" {
		return nil, nil
	}

	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("read the kept content: %w", err)
	}

	if info.Size() > diffReadLimit {
		return nil, fmt.Errorf("%w: %s", errTooLarge, Size(info.Size()))
	}

	data, err := os.ReadFile(path) //nolint:gosec // a blob path crush-checkpoints reported
	if err != nil {
		return nil, fmt.Errorf("read the kept content: %w", err)
	}

	return data, nil
}

// tabCells is how wide a tab is drawn on the diff page.
const tabCells = 4

// diffLines is the diff page: added lines in the diff's added colour, removed ones in its removed colour, hunk headers
// in the info colour, the file names dim and the context plain.
func (v *View) diffLines(palette style.Palette, text int) layout {
	lines := make([]string, 0, len(v.diff))

	for _, line := range v.diff {
		token := style.DiffContext

		switch {
		case strings.HasPrefix(line, "+++"), strings.HasPrefix(line, "---"):
			token = style.FgMoreSubtle
		case strings.HasPrefix(line, "+"):
			token = style.DiffAdded
		case strings.HasPrefix(line, "-"):
			token = style.DiffRemoved
		case strings.HasPrefix(line, "@@"):
			token = style.Info
		default:
		}

		lines = append(lines, palette.Fg(token, cut(strings.ReplaceAll(line, "\t", strings.Repeat(" ", tabCells)), text)))
	}

	return layout{lines: lines}
}

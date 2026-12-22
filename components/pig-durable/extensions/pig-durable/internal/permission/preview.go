package permission

import (
	"fmt"
	"strconv"
	"strings"
)

// Preview is what an edit or a write would change, to show under the prompt's title: "- old" and "+ new" lines for an
// edit, numbered lines for a write. It is "" for any other call. A very long one ends with a line that counts the rest.
func Preview(tool string, input map[string]any) string {
	var lines []string

	switch tool {
	case "edit", "multiedit":
		lines = editLines(input)
	case "write":
		lines = contentLines(input)
	default:
		return ""
	}

	if rest := len(lines) - maxPreviewLines; rest > 0 {
		lines = append(lines[:maxPreviewLines:maxPreviewLines], fmt.Sprintf("… %d more lines are not shown", rest))
	}

	for i, line := range lines {
		lines[i] = visible(strings.ReplaceAll(line, "\t", "    "))
	}

	return strings.Join(lines, "\n")
}

// maxPreviewLines keeps a huge file from filling the dialog.
const maxPreviewLines = 400

// editLines are the edits of a call, each after an "@@" line when there are several.
func editLines(input map[string]any) []string {
	edits, ok := input["edits"].([]any)
	if !ok {
		edits = []any{input}
	}

	var lines []string

	for i, e := range edits {
		edit, ok := e.(map[string]any)
		if !ok {
			continue
		}

		if len(edits) > 1 {
			lines = append(lines, fmt.Sprintf("@@ edit %d of %d", i+1, len(edits)))
		}

		lines = append(lines, diffLines(text(edit, "oldText", "old_string"), text(edit, "newText", "new_string"))...)
	}

	return lines
}

// diffLines are the removed and added lines between two texts; the lines both start and end with are context.
func diffLines(before, after string) []string {
	old, fresh := splitLines(before), splitLines(after)
	head := 0

	for head < min(len(old), len(fresh)) && old[head] == fresh[head] {
		head++
	}

	tail := 0
	for tail < min(len(old), len(fresh))-head && old[len(old)-1-tail] == fresh[len(fresh)-1-tail] {
		tail++
	}

	out := make([]string, 0, len(old)+len(fresh))
	mark := func(prefix string, lines []string) {
		for _, line := range lines {
			out = append(out, prefix+line)
		}
	}

	mark("  ", old[:head])
	mark("- ", old[head:len(old)-tail])
	mark("+ ", fresh[head:len(fresh)-tail])
	mark("  ", old[len(old)-tail:])

	return out
}

// contentLines are the lines a write puts in the file, numbered.
func contentLines(input map[string]any) []string {
	lines := splitLines(text(input, "content"))
	cells := len(strconv.Itoa(len(lines)))

	for i, line := range lines {
		lines[i] = fmt.Sprintf("%*d  %s", cells, i+1, line)
	}

	return lines
}

// splitLines are the lines of s, without an empty one after its last newline.
func splitLines(s string) []string {
	s = strings.TrimSuffix(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	if s == "" {
		return nil
	}

	return strings.Split(s, "\n")
}

// text is the first of keys that input holds as a string.
func text(input map[string]any, keys ...string) string {
	for _, key := range keys {
		if s, ok := input[key].(string); ok {
			return s
		}
	}

	return ""
}

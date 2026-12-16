package crush

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"github.com/8-six/pig-crush/extensions/crush-shared/rowtext"
)

// toolEntries are the /tools screen's data: each tool with the calls the branch made to it.
func toolEntries(p prompt, calls map[string]int) []toolEntry {
	entries := make([]toolEntry, 0, len(p.tools))

	for _, t := range p.tools {
		entries = append(entries, toolEntry{
			Name: t.Name, Source: t.Source, Active: t.Active, Tokens: t.Tokens, Calls: calls[t.Name],
		})
	}

	return entries
}

// toolRows is the /tools screen: a legend of the active and inactive marks, then every tool by source with its
// declaration size and call count.
func toolRows(p rowtext.Paint, r report, width int) []string {
	bySource := map[string][]tool{}

	for _, t := range r.Prompt.tools {
		source := cmp.Or(t.Source, "builtin")
		bySource[source] = append(bySource[source], t)
	}

	if len(bySource) == 0 {
		return []string{p.Do(rowtext.TokenMuted, "No tools.")}
	}

	legend := p.Do(rowtext.TokenSuccess, rowtext.GlyphOn) + " " + p.Do(rowtext.TokenDim, "active") +
		"  " + p.Do(rowtext.TokenDim, rowtext.GlyphOff) + " " + p.Do(rowtext.TokenDim, "inactive")
	rows := []string{legend, ""}

	for i, source := range slices.Sorted(maps.Keys(bySource)) {
		if i > 0 {
			rows = append(rows, "")
		}

		rows = append(rows, rowtext.Heading(p, source, width))

		tools := bySource[source]
		slices.SortFunc(tools, func(a, b tool) int { return cmp.Compare(a.Name, b.Name) })

		for _, t := range tools {
			mark, name := p.Do(rowtext.TokenSuccess, rowtext.GlyphOn), p.Do(rowtext.TokenText, t.Name)
			if !t.Active {
				mark, name = p.Do(rowtext.TokenDim, rowtext.GlyphOff), p.Do(rowtext.TokenDim, t.Name)
			}

			right := rowtext.Count(t.Tokens)
			if n := r.Calls[t.Name]; n > 0 {
				right = fmt.Sprintf("%d calls  %s", n, right)
			}

			rows = append(rows, rowtext.Pair(mark+" "+name, p.Do(rowtext.TokenMuted, right), width))
		}
	}

	return rows
}

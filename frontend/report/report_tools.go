package report

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"github.com/8-six/pig-crush/frontend/style"
)

// Tool is one tool of the session as the Tools screen lists it: its name, source, whether it is active, its
// declaration's token estimate and the calls the branch made to it.
type Tool struct {
	Name   string `json:"name"`
	Source string `json:"source,omitempty"`
	Active bool   `json:"active,omitempty"`
	Tokens int    `json:"tokens,omitempty"`
	Calls  int    `json:"calls,omitempty"`
}

// toolsLines is the Tools page: a legend of the active and inactive marks, then every tool by source with its
// declaration size and call count.
func toolsLines(palette style.Palette, tools []Tool, width int) []string {
	bySource := map[string][]Tool{}

	for _, t := range tools {
		source := cmp.Or(t.Source, "builtin")
		bySource[source] = append(bySource[source], t)
	}

	if len(bySource) == 0 {
		return []string{palette.Fg(style.FgSubtle, "No tools.")}
	}

	legend := palette.Fg(style.Success, style.StatusDot) + " " + palette.Fg(style.FgMoreSubtle, "active") +
		"  " + palette.Fg(style.FgMoreSubtle, style.RadioOff) + " " + palette.Fg(style.FgMoreSubtle, "inactive")
	rows := []string{legend, ""}

	for i, source := range slices.Sorted(maps.Keys(bySource)) {
		if i > 0 {
			rows = append(rows, "")
		}

		rows = append(rows, heading(palette, source, width))

		group := bySource[source]
		slices.SortFunc(group, func(a, b Tool) int { return cmp.Compare(a.Name, b.Name) })

		for _, t := range group {
			mark, name := palette.Fg(style.Success, style.StatusDot), palette.Fg(style.FgBase, t.Name)
			if !t.Active {
				mark, name = palette.Fg(style.FgMoreSubtle, style.RadioOff), palette.Fg(style.FgMoreSubtle, t.Name)
			}

			right := style.Short(t.Tokens)
			if t.Calls > 0 {
				right = fmt.Sprintf("%d calls  %s", t.Calls, right)
			}

			rows = append(rows, pair(mark+" "+name, palette.Fg(style.FgSubtle, right), width))
		}
	}

	return rows
}

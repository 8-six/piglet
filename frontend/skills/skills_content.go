package skills

import (
	"strings"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

const (
	tableMinKey  = 4
	tableKeyGap  = 2
	tableKeyFrac = 3 // the key column is at most 1/3 of the text width
)

// content is the table, the separator and the body, every row no wider than width.
func (v *View) content(palette style.Palette, md *style.Markdown, theme *fe.Theme, width int) []string {
	out := v.table(palette, width)

	if len(v.fields) > 0 {
		out = append(out, palette.Fg(style.Separator, strings.Repeat(style.SectionSeparator, width)))
	}

	rendered, err := md.Render(theme, width, v.body)
	if err != nil {
		rendered = v.body
	}

	for line := range strings.SplitSeq(rendered, "\n") {
		out = append(out, ansi.Truncate(line, width, ""))
	}

	return out
}

// table is the frontmatter as a key column and a wrapped value column.
func (v *View) table(palette style.Palette, width int) []string {
	var out []string

	keyWidth := tableMinKey

	for _, f := range v.fields {
		keyWidth = max(keyWidth, ansi.StringWidth(f.Key))
	}

	keyWidth = min(keyWidth, max(tableMinKey, width/tableKeyFrac))
	valueWidth := max(1, width-keyWidth-tableKeyGap)

	for _, f := range v.fields {
		key := ansi.Truncate(f.Key, keyWidth, style.Ellipsis)
		pad := strings.Repeat(" ", keyWidth-ansi.StringWidth(key)+tableKeyGap)

		for i, line := range strings.Split(ansi.Wrap(f.Value, valueWidth, ""), "\n") {
			label := strings.Repeat(" ", keyWidth+tableKeyGap)
			if i == 0 {
				label = palette.Fg(style.FgMoreSubtle, key) + pad
			}

			out = append(out, label+palette.Fg(style.FgBase, line))
		}
	}

	return out
}

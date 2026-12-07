// Package skills is the skill viewer and everything that reads a skill: the SKILL.md file, its frontmatter, the table
// and the Markdown body the viewer draws, and the card a skill invocation shows in the chat.
//
// The viewer is a scrolled overlay in the shared frame: the frontmatter as a key and value table, a separator, then the
// body rendered as Markdown. It opens from a click on a skill in the sidebar or on a skill card in the chat.
package skills

import (
	"strings"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

const viewPad = 1 // cells between the border and the text

// View is the skill viewer. The zero value is ready; Open fills it.
type View struct {
	dialog.Pane

	name   string
	fields []Field
	body   string

	cacheWidth int
	cache      []string // the rendered content at cacheWidth
}

// Open sets what the viewer shows and scrolls it to the top.
func (v *View) Open(name string, fields []Field, body string) {
	*v = View{name: name, fields: fields, body: body}
}

// Reset drops the rendered content, for a theme change.
func (v *View) Reset() { v.cache, v.cacheWidth = nil, 0 }

//nolint:gochecknoglobals // fixed hints
var viewHints = []dialog.Hint{dialog.HintScroll, dialog.HintPages, dialog.HintClose}

// Render draws the viewer centred in the screen.
func (v *View) Render(palette style.Palette, md *style.Markdown, theme *fe.Theme, columns, rows int) dialog.Block {
	width, height := dialog.Size(columns, rows)
	text := max(1, width-dialog.BorderCells-viewPad*2)

	if v.cache == nil || v.cacheWidth != text {
		v.cache, v.cacheWidth = v.content(palette, md, theme, text), text
	}

	v.Fit(len(v.cache), height)
	v.Scroll(0)

	shown := v.cache[v.Offset():min(v.Offset()+v.Rows(), v.Total())]
	parts := make([]string, 0, len(shown))

	for _, line := range shown {
		parts = append(parts, strings.Repeat(" ", viewPad)+line)
	}

	lines := dialog.Render(palette, width, dialog.Frame{
		Title:     "Skill " + v.name,
		TitleInfo: dialog.ScrollInfo(palette, v.Offset(), v.Rows(), v.Total()),
		Parts:     parts,
		Help:      dialog.HelpLine(palette, viewHints, width-dialog.BorderCells),
	})
	x, y := dialog.Place("", columns, rows, width, len(lines))

	return dialog.Block{Lines: lines, X: x, Y: y}
}

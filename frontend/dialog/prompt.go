package dialog

import (
	"github.com/8-six/pig-crush/frontend/style"
)

// Prompt is a dialog that asks for one line of text, such as a session's new name.
type Prompt struct {
	Title string
	Input Input
	Hints []Hint
}

// Prompt draws p in the shared dialog frame, centred in area.
func (m *Modal) Prompt(palette style.Palette, id string, p Prompt, area Area) Block {
	if m.id != id {
		m.id, m.scroll = id, Scroll{}
	}

	width := max(0, min(MaxWidth, area.W))
	inner := max(0, width-BorderCells)
	row := " " + palette.Fg(style.Primary, ">") + " " + p.Input.view(palette, max(0, inner-promptCells))
	lines := Render(palette, width, Frame{
		Title: p.Title,
		Parts: []string{"", row, ""},
		Help:  HelpLine(palette, p.Hints, inner),
	})

	x, y := Place("", area, width, len(lines))

	return Block{Lines: lines, X: x, Y: y}
}

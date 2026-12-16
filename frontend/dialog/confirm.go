package dialog

import (
	"github.com/8-six/pig-crush/frontend/style"
)

// Confirm is a dialog that asks a yes-or-no question and names what it acts on, such as the session to delete.
type Confirm struct {
	Title string
	Text  string
	Hints []Hint
}

// Confirm draws c in the shared dialog frame, centred in area, wrapping Text at word boundaries inside the frame.
func (m *Modal) Confirm(palette style.Palette, id string, c Confirm, area Area) Block {
	if m.id != id {
		m.id, m.scroll = id, Scroll{}
	}

	width := max(0, min(MaxWidth, area.W))
	inner := max(0, width-BorderCells)
	text := Wrap(palette, style.FgBase, c.Text, max(1, inner-padCells))

	for i := range text {
		text[i] = " " + text[i]
	}

	parts := append([]string{""}, text...)
	parts = append(parts, "")

	lines := Render(palette, width, Frame{
		Title: c.Title,
		Parts: parts,
		Help:  HelpLine(palette, c.Hints, inner),
	})

	x, y := Place("", area, width, len(lines))

	return Block{Lines: lines, X: x, Y: y}
}

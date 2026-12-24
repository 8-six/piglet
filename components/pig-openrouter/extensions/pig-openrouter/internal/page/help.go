package page

import (
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
)

// hint is a key as the help line names it, what it does, and what a click on it presses.
type hint struct {
	key, does string
	press     Key
}

// help is the last row. Hints that do not fit go, the last ones first, and enter and esc stay.
func (p *Page) help(width int) string {
	hints, esc := p.hints()
	sep := " " + rowtext.GlyphSeparator + " "
	left := width - esc.cells()
	hints = withEnter(hints, left, rowtext.Visible(sep))

	at := sideCells
	p.keys = p.keys[:0]

	var out strings.Builder // whose writes cannot fail

	for _, h := range hints {
		cells := h.cells() + rowtext.Visible(sep)
		if left < cells {
			break
		}

		left -= cells

		p.keys = append(p.keys, keySpan{at, at + h.cells(), h.press})
		at += cells

		_, _ = out.WriteString(p.hint(h) + p.Paint.Do(rowtext.TokenDim, sep))
	}

	p.keys = append(p.keys, keySpan{at, at + esc.cells(), esc.press})

	return out.String() + p.hint(esc)
}

// withEnter is hints, without the ones before enter when enter would not fit after them.
func withEnter(hints []hint, left, sep int) []hint {
	for i, h := range hints {
		left -= h.cells() + sep

		if h.press == Enter && left < 0 {
			return hints[i:]
		}
	}

	return hints
}

// keySpan is where the help line shows a key.
type keySpan struct {
	from, to int
	press    Key
}

// clickHelp presses the key of the help line at column.
func (p *Page) clickHelp(column int) (closes bool) {
	for _, span := range p.keys {
		if column >= span.from && column < span.to && span.press != None {
			return p.Press(span.press, "")
		}
	}

	return false
}

func (h hint) cells() int { return rowtext.Visible(h.key) + 1 + rowtext.Visible(h.does) }

func (p *Page) hint(h hint) string {
	return p.Paint.Strong(rowtext.TokenMuted, h.key) + p.Paint.Do(rowtext.TokenDim, " "+h.does)
}

func (p *Page) hints() (keys []hint, esc hint) {
	const keyEnter = "enter"

	choose, tabs, closing := hint{"↑/↓", "choose", None}, hint{"tab", "next tab", Right}, hint{"esc", "close", Escape}

	switch {
	case p.editing != nil:
		closing.does = "cancel"

		return []hint{{keyEnter, "save", Enter}}, closing
	case p.opened != "":
		closing.does = "back"

		return []hint{choose, {keyEnter, "change", Enter}}, closing
	case p.tab == tabRouting:
		return []hint{choose, {keyEnter, "change", Enter}, {"delete", "clear", Delete}, tabs}, closing
	case p.tab == tabAccount:
		return []hint{{"↑/↓", "scroll", None}, tabs}, closing
	default:
	}

	if p.filter != "" {
		closing.does = "clear the filter"
	}

	if len(p.shown()) == 0 {
		return []hint{tabs}, closing
	}

	return []hint{choose, {keyEnter, "open", Enter}, tabs}, closing
}

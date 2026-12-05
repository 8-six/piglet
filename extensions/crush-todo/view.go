package crushtodo

import (
	"fmt"
	"strings"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// paint colours text with a theme token; the zero painter leaves it plain.
type paint func(token, text string) string

func (p paint) do(token, text string) string {
	if p == nil {
		return text
	}

	return p(token, text)
}

// painter colours with the active theme; without a UI, or after the session was replaced, text stays plain.
func painter(ctx sdk.Context) (p paint) {
	defer func() {
		if recover() != nil {
			p = nil
		}
	}()

	if !ctx.HasUI() {
		return nil
	}

	theme := ctx.UITheme()

	return func(token, text string) (out string) {
		defer func() {
			if recover() != nil { // an unknown token panics
				out = text
			}
		}()

		if text == "" {
			return text
		}

		return theme.Fg(token, text)
	}
}

// cut shortens text to width runes, ending in an ellipsis when it was cut.
func cut(text string, width int) string {
	r := []rune(text)
	if len(r) <= width {
		return text
	}

	return string(r[:max(width-1, 0)]) + "…"
}

const (
	minTask   = 8 // the pill drops the task when less room than this is left for it
	padCells  = 2 // a cell of padding on each side of the dialog's rows
	glyphCols = 2 // a glyph and the space after it
)

// pill is the one line above the editor: `To-Do 2/5 → writing tests`, the task cut to fit width.
func pill(p paint, l list, width int) string {
	done, total := l.counts()
	progress := fmt.Sprintf("%d/%d", done, total)
	line := p.do(tokenAccent, "To-Do") + " " + p.do(tokenMuted, progress)

	it, ok := l.current()
	if !ok {
		return line
	}

	room := width - len("To-Do ") - len(progress) - glyphCols - glyphCols
	if room < minTask {
		return line
	}

	return line + "  " + p.do(tokenAccent, glyphCurrent) + " " + p.do(tokenText, cut(it.label(), room))
}

// row is one item with its glyph in the status colour; a finished one is dim.
func row(p paint, it item, width int) string {
	text := cut(it.label(), max(width-glyphCols, 1))

	switch it.Status {
	case completed:
		return p.do(tokenSuccess, glyphDone) + " " + p.do(tokenDim, text)
	case inProgress:
		return p.do(tokenAccent, glyphCurrent) + " " + p.do(tokenText, text)
	default:
		return p.do(tokenDim, glyphPending) + " " + p.do(tokenMuted, text)
	}
}

// screen is the /todos rows: the title (the frontend frames the rows as they come), progress, then the items.
func screen(p paint, l list, width int) []string {
	done, total := l.counts()
	inner := max(width-padCells, 1)

	rows := []string{
		" " + p.do(tokenAccent, "To-do") + " " + p.do(tokenBorder, strings.Repeat("╱", max(inner-len("To-do")-1, 0))),
		"",
	}

	if total == 0 {
		rows = append(rows, " "+p.do(tokenMuted, "No list yet: the agent writes one for work with several steps."))
	} else {
		rows = append(rows, " "+p.do(tokenMuted, fmt.Sprintf("%d of %d done", done, total)), "")
	}

	for _, it := range l.Items {
		rows = append(rows, " "+row(p, it, inner))
	}

	return append(rows, "", " "+p.do(tokenDim, "esc close"))
}

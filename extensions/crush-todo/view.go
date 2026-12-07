package crushtodo

import (
	"fmt"

	"github.com/8-six/pig-crush/extensions/crush-shared/rowtext"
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

	return line + "  " + p.do(tokenAccent, rowtext.GlyphCurrent) + " " + p.do(tokenText, rowtext.Cut(it.label(), room))
}

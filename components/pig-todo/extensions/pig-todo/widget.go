package pigtodo

import (
	"fmt"
	"slices"

	"github.com/8-six/truffle/extensions/pig-kit/cards"
	"github.com/8-six/truffle/extensions/pig-kit/rowtext"
	"github.com/8-six/truffle/extensions/pig-kit/value"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

const (
	boxCells = 7 // the margins and the box Truffle draws around the editor
	minPill  = 24
)

// pillWidth is the room the box around the editor leaves the pill.
func pillWidth(ctx sdk.Context) int {
	return max(ctx.Width()-boxCells, minPill)
}

// todoBody is the to-do list a todo call sent, completed first, then in progress, then pending, each with its glyph.
func todoBody(p rowtext.Paint, args map[string]any, r cards.Result) []string {
	items, _ := args["todos"].([]any)

	type entry struct {
		rank int
		row  string
	}

	var entries []entry

	for _, raw := range items {
		fields, ok := raw.(map[string]any)
		if !ok {
			continue
		}

		label := value.As[string](fields["content"])

		switch value.As[string](fields["status"]) {
		case "completed":
			entries = append(entries, entry{0, mark(p, rowtext.TokenSuccess, rowtext.GlyphDone, label)})
		case "in_progress":
			if form := value.As[string](fields["activeForm"]); form != "" {
				label = form
			}

			entries = append(entries, entry{1, mark(p, rowtext.TokenAccent, rowtext.GlyphRunning, label)})
		default:
			entries = append(entries, entry{2, mark(p, rowtext.TokenMuted, rowtext.GlyphPending, label)})
		}
	}

	if len(entries) == 0 {
		return cards.Output(p, args, r)
	}

	slices.SortStableFunc(entries, func(a, b entry) int { return a.rank - b.rank })

	rows := make([]string, len(entries))
	for i, e := range entries {
		rows[i] = e.row
	}

	return rows
}

// mark is one to-do row: the glyph in its status colour, then the text.
func mark(p rowtext.Paint, token, glyph, text string) string {
	return p.Do(token, glyph) + " " + p.Do(rowtext.TokenText, text)
}

func glyph(status string) string {
	switch status {
	case completed:
		return rowtext.GlyphDone
	case inProgress:
		return rowtext.GlyphRunning
	default:
		return rowtext.GlyphPending
	}
}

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

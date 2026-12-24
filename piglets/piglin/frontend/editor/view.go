package editor

import (
	"strings"
	"unicode/utf16"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

// units counts the UTF-16 code units of runes.
func units(runes []rune) int { return len(utf16.Encode(runes)) }

// units16 is the UTF-16 code units of runes.
func units16(runes []rune) []uint16 { return utf16.Encode(runes) }

// utf16Units is the UTF-16 code units of s.
func utf16Units(s string) []uint16 { return units16([]rune(s)) }

// Options are the parts of the editor's look that the session decides.
type Options struct {
	// Rows is the most rows of text, at most [MaxTextRows]; 0 is that many.
	Rows int
	// From and To are the selected UTF-16 range; empty for no selection.
	From, To int
	// Blocks draws a pasted image's path as one block.
	Blocks bool
	// Hover is the UTF-16 start of the hovered image block, or -1.
	Hover int
	// Starting shows the starting placeholder while PiG's input loop is not yet taking input.
	Starting bool
}

// ViewWith is View with a selection, image blocks and a hovered block.
func ViewWith(palette style.Palette, ed fe.Editor, width, pick int, state State, opt Options) []string {
	var lines []string

	if ed.Text == "" {
		placeholder := Placeholder(state, pick)
		if ed.Placeholder != "" {
			placeholder = ed.Placeholder
		}

		if opt.Starting {
			placeholder = startingPlaceholder
		}

		lines = append(lines, emptyRow(palette, placeholder))
	} else {
		lines = append(lines, textRows(palette, ed, width, opt)...)
	}

	return lines
}

// withCursor draws a block cursor on the cell at col of s, or after it.
func withCursor(s string, col int) string {
	head := ansi.Truncate(s, col, "")
	rest := ansi.Cut(s, col, ansi.StringWidth(s)+1)

	if rest == "" {
		return head + style.Reverse(" ")
	}

	cell := ansi.Truncate(rest, 1, "")

	return head + style.Reverse(cell) + ansi.Cut(rest, 1, ansi.StringWidth(rest)+1)
}

// paintRow draws the atoms of a row: image blocks as chips, the rest with the selection.
func paintRow(palette style.Palette, atoms []Atom, opt Options) string {
	var out strings.Builder

	for _, a := range atoms {
		if a.Block == nil {
			text := paintSpan(palette, a.Text, a.Start, opt.From, opt.To)
			if opt.From >= opt.To {
				text = pasteMarker.ReplaceAllStringFunc(text, func(mark string) string {
					return palette.Fg(style.AccentText, mark)
				})
			}

			_, _ = out.WriteString(text)

			continue
		}

		_, _ = out.WriteString(paintBlock(palette, a, opt)) // writes to a [strings.Builder] cannot fail
	}

	return out.String()
}

// paintBlock draws an image block as a badge.
func paintBlock(palette style.Palette, a Atom, opt Options) string {
	switch {
	case opt.From < opt.To && a.Start >= opt.From && a.Block.To <= opt.To:
		return palette.Fill(style.Selected, style.Text, a.Text)
	case opt.Hover == a.Start:
		return style.Strong(palette.Fill(style.InfoBg, style.Info, a.Text))
	default:
		return palette.Fill(style.InfoBg, style.Info, a.Text)
	}
}

// paintSpan draws the runes of row, which starts at UTF-16 offset start, that lie in [from, to) as selected.
func paintSpan(palette style.Palette, row string, start, from, to int) string {
	var out, run strings.Builder

	flush := func() {
		if run.Len() > 0 {
			_, _ = out.WriteString(palette.Fill(style.Selected, style.Text, run.String()))
			run.Reset()
		}
	}

	at := start

	for _, r := range row {
		width := len(utf16.Encode([]rune{r}))

		if at >= from && at < to {
			_, _ = run.WriteRune(r) // writes to a [strings.Builder] cannot fail
		} else {
			flush()

			_, _ = out.WriteRune(r) // writes to a [strings.Builder] cannot fail
		}

		at += width
	}

	flush()

	return out.String()
}

// emptyRow is the first row of an empty editor: the prompt, the cursor and the placeholder.
func emptyRow(palette style.Palette, placeholder string) string {
	return withCursor(palette.Fg(style.TextSubtle, placeholder), 0)
}

// textRowsOf is the most rows of text, as [Options.Rows] says.
func textRowsOf(rows int) int {
	if rows <= 0 {
		return MaxTextRows
	}

	return min(rows, MaxTextRows)
}

// textRows are the rows of the text that show: the window around the cursor, each with its prompt.
func textRows(palette style.Palette, ed fe.Editor, width int, opt Options) []string {
	lay := Wrap(ed.Text, ed.Cursor, width)
	if opt.Blocks {
		lay = WrapBlocks(ed.Text, ed.Cursor, width)
	}

	top, bottom := window(len(lay.Rows), lay.CursorRow, textRowsOf(opt.Rows))
	rows := make([]string, 0, bottom-top)

	for i := top; i < bottom; i++ {
		text := paintRow(palette, lay.Atoms[i], opt)

		if opt.From >= opt.To && i == lay.CursorRow {
			text = withCursor(text, lay.CursorCol)
		}

		rows = append(rows, text)
	}

	return rows
}

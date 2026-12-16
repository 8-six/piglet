// Package editor paints Crush's prompt: glyphs, placeholders, a height that grows with the text, the cursor, attachment
// chips and the help row under it.
package editor

import (
	"strings"
	"unicode/utf16"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

//nolint:gochecknoglobals // Crush's fixed placeholder texts
var (
	readyPlaceholders   = []string{"Ready!", "Ready...", "Ready?", "Ready for instructions"}
	workingPlaceholders = []string{"Working!", "Working...", "Brrrrr...", "Prrrrrrrr...", "Processing...", "Thinking..."}
)

// Placeholder is the hint shown while the editor is empty; pick selects one of Crush's texts and stays fixed per run.
func Placeholder(state State, pick int) string {
	texts := readyPlaceholders
	if state == Working {
		texts = workingPlaceholders
	}

	return texts[pick%len(texts)]
}

// View paints the editor in width cells: a chip row only when there are chips, then the text rows padded to the minimum
// height with `:::` rows as Crush's textarea does, and a blank row below. pick selects Crush's placeholder text and
// state switches to its working texts.
func View(palette style.Palette, ed fe.Editor, width, pick int, state State) []string {
	return ViewSelected(palette, ed, width, pick, state, 0, 0)
}

// ViewSelected is View with the UTF-16 range [from, to) of the text drawn as selected; the cursor gives way to it.
func ViewSelected(palette style.Palette, ed fe.Editor, width, pick int, state State, from, to int) []string {
	return ViewWith(palette, ed, width, pick, state, Options{From: from, To: to, Hover: -1})
}

// startingPlaceholder replaces the ready placeholder while PiG's input loop is not yet taking input.
const startingPlaceholder = "Starting..."

// Options are the parts of the editor's look that the session decides.
type Options struct {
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

	chips := Chips(ed.Text)
	if len(chips) > 0 {
		lines = append(lines, ChipRow(palette, chips, width))
	}

	first := len(lines)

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

	for len(lines) < first+MinTextRows {
		lines = append(lines, promptAt(palette, len(lines)-first))
	}

	return append(lines, "")
}

func promptFirst(palette style.Palette) string {
	return palette.Bold(style.Success, " "+style.PromptFirst)
}

func promptAt(palette style.Palette, row int) string {
	if row == 0 {
		return promptFirst(palette)
	}

	return palette.Fg(style.FgMostSubtle, style.PromptMore)
}

// withCursor draws a block cursor on the cell at col of s, or after it.
func withCursor(s string, col int) string {
	head := ansi.Truncate(s, col, "")
	rest := ansi.Cut(s, col, ansi.StringWidth(s)+1)

	if rest == "" {
		return head + "\x1b[7m \x1b[27m"
	}

	cell := ansi.Truncate(rest, 1, "")

	return head + "\x1b[7m" + cell + "\x1b[27m" + ansi.Cut(rest, 1, ansi.StringWidth(rest)+1)
}

// paintRow draws the atoms of a row: image blocks as chips, the rest with the selection.
func paintRow(palette style.Palette, atoms []Atom, opt Options) string {
	var out strings.Builder

	for _, a := range atoms {
		if a.Block == nil {
			// Writes to a [strings.Builder] cannot fail.
			_, _ = out.WriteString(paintSpan(palette, a.Text, a.Start, opt.From, opt.To))

			continue
		}

		_, _ = out.WriteString(paintBlock(palette, a, opt)) // writes to a [strings.Builder] cannot fail
	}

	return out.String()
}

// paintBlock draws an image block like an attachment chip; hovered and selected blocks shift colour.
func paintBlock(palette style.Palette, a Atom, opt Options) string {
	switch {
	case opt.From < opt.To && a.Start >= opt.From && a.Block.To <= opt.To:
		return palette.Fill(style.Primary, style.OnPrimary, a.Text)
	case opt.Hover == a.Start:
		return palette.Bg(style.FgSubtle, palette.Fg(style.FgBase, a.Text))
	default:
		return palette.Bg(style.FgMoreSubtle, palette.Fg(style.FgBase, a.Text))
	}
}

// paintSpan draws the runes of row, which starts at UTF-16 offset start, that lie in [from, to) as selected.
func paintSpan(palette style.Palette, row string, start, from, to int) string {
	var out, run strings.Builder

	flush := func() {
		if run.Len() > 0 {
			// Writes to a [strings.Builder] cannot fail.
			_, _ = out.WriteString(palette.Fill(style.Primary, style.OnPrimary, run.String()))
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
	return promptFirst(palette) + withCursor(palette.Fg(style.FgMoreSubtle, placeholder), 0)
}

// textRows are the rows of the text that show: the window around the cursor, each with its prompt.
func textRows(palette style.Palette, ed fe.Editor, width int, opt Options) []string {
	lay := Wrap(ed.Text, ed.Cursor, width-PromptWidth)
	if opt.Blocks {
		lay = WrapBlocks(ed.Text, ed.Cursor, width-PromptWidth)
	}

	top, bottom := window(len(lay.Rows), lay.CursorRow, MaxTextRows)
	rows := make([]string, 0, bottom-top)

	for i := top; i < bottom; i++ {
		text := paintRow(palette, lay.Atoms[i], opt)

		if opt.From >= opt.To && i == lay.CursorRow {
			text = withCursor(text, lay.CursorCol)
		}

		rows = append(rows, promptAt(palette, i)+text)
	}

	return rows
}

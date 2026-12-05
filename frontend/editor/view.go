package editor

import (
	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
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
// state switches to its
// working texts.
func View(palette style.Palette, ed fe.Editor, width, pick int, state State) []string {
	var lines []string

	chips := Chips(ed.Text)
	if len(chips) > 0 {
		lines = append(lines, ChipRow(palette, chips, width))
	}

	first := len(lines)

	if ed.Text == "" {
		placeholder := palette.Fg(style.FgMoreSubtle, Placeholder(state, pick))
		if ed.Placeholder != "" {
			placeholder = palette.Fg(style.FgMoreSubtle, ed.Placeholder)
		}

		lines = append(lines, promptFirst(palette)+withCursor(placeholder, 0))
	} else {
		lay := Wrap(ed.Text, ed.Cursor, width-PromptWidth)
		from, to := window(len(lay.Rows), lay.CursorRow, MaxTextRows)

		for i := from; i < to; i++ {
			text := lay.Rows[i]
			if i == lay.CursorRow {
				text = withCursor(text, lay.CursorCol)
			}

			lines = append(lines, promptAt(palette, i)+text)
		}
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

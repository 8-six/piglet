package editor

import (
	"strings"

	"github.com/8-six/piglin/frontend/style"
)

// PromptCells is the width of the column of prompts to the left of the text.
const PromptCells = 4

// Prompt is what stands before the rows of the text. The column tells where the keys go and what enter does.
type Prompt struct {
	Shell   bool // enter runs the text in the shell
	Focused bool
}

// Row is the prompt of a row, first for the one the text starts on. Every later row has the dots.
func (o Prompt) Row(p style.Palette, first bool) string {
	switch {
	case !o.Focused:
		return p.Fg(style.TextSubtle, style.PromptDots) + " "
	case o.Shell && first:
		return style.Strong(p.Fill(style.Accent, style.OnAccent, " "+style.PromptShell+" ")) + " "
	case o.Shell:
		return p.Fg(style.Accent, style.PromptDots) + " "
	case first:
		return strings.Repeat(" ", PromptCells-2) + p.Bold(style.Success, style.PromptMark) + " " //nolint:mnd // the mark
	default:
		return p.Mix(style.Success, style.Base, dotsFade, style.PromptDots) + " "
	}
}

// dotsFade is how far the dots recede from the mark's colour into the background, in percent.
const dotsFade = 45

// Scrolled reports whether the rows that show leave out the first one, in an editor of opt.
func Scrolled(text string, cursor, width int, opt Options) bool {
	lay := Wrap(text, cursor, width)
	if opt.Blocks {
		lay = WrapBlocks(text, cursor, width)
	}

	top, _ := window(len(lay.Rows), lay.CursorRow, textRowsOf(opt.Rows))

	return top > 0
}

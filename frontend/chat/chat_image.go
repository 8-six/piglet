package chat

import (
	"regexp"
	"strings"

	"github.com/8-six/pig-crush/frontend/editor"
	"github.com/8-six/pig-crush/frontend/style"
)

var imageToken = regexp.MustCompile(regexp.QuoteMeta(style.ImageIcon) + `\x{a0}image\x{a0}#\d+`)

// chipText swaps the pasted image paths of a user message for tokens the renderer keeps whole.
func (c *Chat) chipText(text string) string {
	if !c.look.ImageBlocks {
		return text
	}

	return editor.ReplaceBlocks(text, editor.Block.Token)
}

// chipLines paints the tokens left in rendered lines as image chips, drawn like the composer's.
func (c *Chat) chipLines(lines []string) []string {
	if !c.look.ImageBlocks {
		return lines
	}

	out := make([]string, len(lines))

	for i, line := range lines {
		out[i] = imageToken.ReplaceAllStringFunc(line, func(token string) string {
			chip := " " + strings.ReplaceAll(token, " ", " ") + " "

			return c.palette.Bg(style.FgMoreSubtle, c.palette.Fg(style.FgBase, chip))
		})
	}

	return out
}

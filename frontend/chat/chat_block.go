package chat

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

// The role labels of the message blocks; a tool block's label is the tool's name.
const (
	labelUser      = "User"
	labelAssistant = "Assistant"
)

// painter paints text in a token: the palette's Fg, or its hover shift.
type painter func(style.Token, string) string

// blockHeader is how every block starts, whatever its role: an icon, the role label in its token, and a space for the
// caller's detail. The body of the block starts under the label.
func blockHeader(icon, label string, token style.Token, fg painter) string {
	return icon + " " + fg(token, label) + " "
}

// block is a header row over body rows, each behind rail. It is the one shape of the user and assistant blocks; tool
// cards keep their own body but start with the same header.
func block(header string, body []string, rail string) []string {
	out := make([]string, 0, 1+len(body))
	out = append(out, header)

	return append(out, prefixed(body, rail)...)
}

// box fills a row to width on the faint background, in the foreground token.
func (c *Chat) box(foreground style.Token, line string, width int) string {
	painted := c.palette.Fg(foreground, line)
	filler := strings.Repeat(" ", max(0, width-ansi.StringWidth(line)))

	return c.palette.Bg(style.BgLeastVisible, painted+filler)
}

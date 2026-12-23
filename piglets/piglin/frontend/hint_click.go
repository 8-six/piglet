package frontend

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/style"
)

// hintKeys are the footer keys a click presses, with what the terminal sends for each. A pair such as "↑/↓" is no
// single key.
//
//nolint:gochecknoglobals // a fixed table
var hintKeys = map[string]string{
	keyEsc: "\x1b", "n/esc": "\x1b", keyEnter: "\r", "tab": "\t", "space": " ", "ctrl+n": "\x0e", "ctrl+o": "\x0f",
	"p": "\x1bp", // pins while a filter is typed too
	"c": "c", "d": "d", "m": "m", "n": "n", "r": "r", "w": "w", "y": "y", "z": "z",
}

// hotHints registers the keys in the footer of a dialog the frontend draws: the rows after its last blank one.
func (s *session) hotHints(block dialog.Block) {
	if block.Docked || block.Node != "" {
		return
	}

	for i := len(block.Lines) - 1; i > 0; i-- {
		plain := ansi.Strip(block.Lines[i])
		if strings.Trim(plain, style.FrameVertical+" ") == "" {
			return
		}

		if strings.HasPrefix(plain, style.FrameBottomLeft) {
			continue
		}

		col := block.X

		for pair := range strings.SplitSeq(plain, hintSep) {
			text := strings.TrimLeft(pair, style.FrameVertical+" ")
			from := col + ansi.StringWidth(pair) - ansi.StringWidth(text)
			key, _, described := strings.Cut(text, " ")

			if hintKeys[key] != "" && described {
				to := from + ansi.StringWidth(strings.TrimRight(text, style.FrameVertical+" "))
				s.hot.Add(hotTarget{ID: hotID(kindHint, key), Row: block.Y + i, From: from, To: to})
			}

			col += ansi.StringWidth(pair + hintSep)
		}
	}
}

// hintClick presses the footer key under the pointer.
func (s *session) hintClick(at mousePoint) bool {
	input := hintKeys[s.hotName(at, kindHint)]

	switch {
	case input == "":
		return false
	case !s.overlayOpen():
		return s.pickerInput(input)
	case s.overlayInput(input):
	default: // the viewer closed, and the key was for the overlay of PiG behind it
		s.dismissReport()
	}

	return true
}

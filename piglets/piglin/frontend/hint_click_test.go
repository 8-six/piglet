package frontend

import (
	"strings"
	"testing"

	"github.com/8-six/piglin/frontend/dialog"
)

func TestHintClick_PressesTheKeyOfTheFooter(t *testing.T) {
	s, _ := testSession(t)
	s.openCommands()

	block := s.mouse.blocks[0]
	row := len(block.Lines) - 2
	line := block.Lines[row]

	if s.hot.At(block.Y+row, block.X+2) != "" {
		t.Error("the arrow keys take a click")
	}

	for col := block.X; col < block.X+len(line); col++ {
		if s.hotName(mousePoint{Row: block.Y + row, Col: col}, kindHint) == keyEsc {
			if !s.hintClick(mousePoint{Row: block.Y + row, Col: col}) || s.choose.open {
				t.Error("a click on esc left the overlay open")
			}

			return
		}
	}

	t.Errorf("esc is no target in %q: %+v", line, s.hot.targets)
}

func TestHotHints_OnlyInTheFooterOfOwnDialogs(t *testing.T) {
	s, _ := testSession(t)
	lines := strings.Split("╭──╮\n│ esc body │\n│          │\n│ x stop · esc close │\n╰──╯", "\n")

	for _, block := range []dialog.Block{{Lines: lines, Docked: true}, {Lines: lines, Node: "n"}} {
		s.hotHints(block)
	}

	if len(s.hot.targets) != 0 {
		t.Errorf("targets of PiG's blocks = %+v", s.hot.targets)
	}

	s.hotHints(dialog.Block{Lines: lines})

	if len(s.hot.targets) != 1 || s.hot.At(3, 11) != hotID(kindHint, keyEsc) || s.hot.At(3, 20) != "" {
		t.Errorf("targets = %+v", s.hot.targets)
	}
}

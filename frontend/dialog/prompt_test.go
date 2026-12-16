package dialog

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestPromptDrawsATextInputInTheDialogFrame(t *testing.T) {
	var modal Modal

	block := modal.Prompt(style.Palette{}, "rename", Prompt{
		Title: "Rename session",
		Input: Input{Text: "Alpha", Cursor: 5, Anchor: 5},
		Hints: []Hint{{Key: KeyEnter, Desc: "rename"}, {Key: HintClose.Key, Desc: "cancel"}},
	}, area(80, 24))

	text := ansi.Strip(strings.Join(block.Lines, "\n"))
	for _, want := range []string{"Rename session", "> Alpha", "enter rename", "esc cancel"} {
		if !strings.Contains(text, want) {
			t.Errorf("prompt lacks %q:\n%s", want, text)
		}
	}

	for i, line := range block.Lines {
		if width := ansi.StringWidth(line); width != MaxWidth {
			t.Errorf("row %d width = %d, want %d", i, width, MaxWidth)
		}
	}

	if block.X != (80-MaxWidth)/2 || block.Y != (24-len(block.Lines))/2 {
		t.Errorf("block at %d,%d, want it centred in the area", block.X, block.Y)
	}
}

func TestPromptShowsTheCursorInAnEmptyInput(t *testing.T) {
	var modal Modal

	block := modal.Prompt(style.Palette{}, "rename", Prompt{
		Title: "Rename session",
		Input: Input{},
		Hints: []Hint{HintClose},
	}, area(80, 24))

	joined := strings.Join(block.Lines, "\n")
	if !strings.Contains(joined, "> \x1b[7m \x1b[27m") {
		t.Errorf("empty prompt lacks the block cursor:\n%s", ansi.Strip(joined))
	}
}

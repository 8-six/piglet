package dialog

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestConfirmDrawsTheQuestionInTheDialogFrame(t *testing.T) {
	var modal Modal

	block := modal.Confirm(style.Palette{}, "delete", Confirm{
		Title: "Delete session",
		Text:  `Delete "Alpha plan"? This cannot be undone.`,
		Hints: []Hint{{Key: "y", Desc: "delete"}, {Key: HintClose.Key, Desc: "cancel"}},
	}, area(80, 24))

	text := ansi.Strip(strings.Join(block.Lines, "\n"))
	wants := []string{
		"Delete session", `Delete "Alpha plan"? This cannot be undone.`, "y delete", "esc cancel",
	}

	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("confirm lacks %q:\n%s", want, text)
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

func TestConfirmWrapsALongSessionTitleInsideTheFrame(t *testing.T) {
	var modal Modal

	title := strings.Repeat("a very long session title ", 6)
	block := modal.Confirm(style.Palette{}, "delete", Confirm{
		Title: "Delete session",
		Text:  `Delete "` + title + `"? This cannot be undone.`,
		Hints: []Hint{{Key: "y", Desc: "delete"}, {Key: HintClose.Key, Desc: "cancel"}},
	}, area(80, 24))

	for i, line := range block.Lines {
		if width := ansi.StringWidth(line); width != MaxWidth {
			t.Errorf("row %d width = %d, want %d", i, width, MaxWidth)
		}
	}

	text := ansi.Strip(strings.Join(block.Lines, "\n"))
	if !strings.Contains(text, "This cannot be undone.") {
		t.Errorf("wrapped confirm lost its end:\n%s", text)
	}
}

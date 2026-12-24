package editor

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

func TestViewWith_MarksAPasteOnce(t *testing.T) {
	text := "a [paste #1 +3 lines] b"
	rows := ViewWith(style.Palette{style.AccentText: "#ff0000"}, fe.Editor{Text: text}, 40, 0, Drafting, Options{})

	if ansi.Strip(rows[0]) != text+" " && ansi.Strip(rows[0]) != text {
		t.Errorf("row = %q", rows[0])
	}

	if !strings.Contains(rows[0], "m[paste #1 +3 lines]") {
		t.Errorf("the mark is not coloured: %q", rows[0])
	}
}

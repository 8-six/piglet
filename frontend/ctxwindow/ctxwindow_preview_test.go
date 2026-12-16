package ctxwindow

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestContextPreviewShowsItems(t *testing.T) {
	v := viewOf("blocks")
	v.Choose(0)

	out := plain(v.Render(style.Palette{}, area(120, 40), -1))
	for _, want := range []string{"System Prompt", "Largest items", "You are", "helpful"} {
		if !strings.Contains(out, want) {
			t.Errorf("preview lacks %q:\n%s", want, out)
		}
	}
}

func TestWrapRunesKeepsWordsWhole(t *testing.T) {
	pieces := wrapRunes("see files", 7)

	if strings.Join(pieces, "|") != "see|files" {
		t.Errorf("wrapRunes = %q, want one word per row", pieces)
	}
}

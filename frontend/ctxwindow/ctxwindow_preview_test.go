package ctxwindow

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestContextPreviewShowsItems(t *testing.T) {
	v := viewOf("blocks")
	v.Choose(0)

	out := plain(v.Render(style.Palette{}, 120, 40, -1))
	for _, want := range []string{"System Prompt", "Largest items", "You are", "helpful"} {
		if !strings.Contains(out, want) {
			t.Errorf("preview lacks %q:\n%s", want, out)
		}
	}
}

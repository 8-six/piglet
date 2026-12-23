package hints

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

func TestRenderTokens_AndFit(t *testing.T) {
	palette := style.Palette{style.TextMuted: "#b9b7c4", style.TextSubtle: "#9693a3"}
	rendered := RenderTokens(palette, []Item{{"enter", "send"}, {keyEsc, "close"}}, nil)
	plain := ansi.Strip(rendered)

	if !strings.Contains(plain, "enter send • esc close") {
		t.Fatalf("rendered = %q", plain)
	}

	items := []Item{{"a", "one"}, {"b", "two"}, {keyEsc, "close"}}
	chosen := Fit(items, 17, true)

	if len(chosen) != 2 || chosen[0].Key != "a" || chosen[1].Key != keyEsc {
		t.Fatalf("esc is not last: %#v", chosen)
	}
}

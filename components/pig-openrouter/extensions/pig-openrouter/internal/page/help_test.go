package page

import (
	"strings"
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
)

func TestClickHelp_PressesTheKey(t *testing.T) {
	t.Parallel()

	p, _ := testPage(t)
	click := func(text string) bool {
		rows := p.Render(testWidth)
		before, _, _ := strings.Cut(rows[p.helpRow], text)

		return p.Click(p.helpRow, len([]rune(before)), 1)
	}

	if click("tab next"); p.tab != tabRouting {
		t.Errorf("tab = %d", p.tab)
	}

	if click("↑/↓"); p.tab != tabRouting || p.at[tabRouting] != 0 {
		t.Error("a pair of keys was pressed")
	}

	if !p.Click(titleRow, 0, 1) {
		t.Error("a click beside the screen does not close it")
	}

	p.filter = "x"

	if p.Click(titleRow, 0, 1) {
		t.Error("a click beside the screen loses the filter")
	}

	if !click("esc close") {
		t.Error("esc does not close")
	}
}

func TestHelp_KeepsEnterWhenLittleFits(t *testing.T) {
	t.Parallel()

	p, _ := testPage(t)

	if row := p.Render(testWidth)[p.helpRow]; !strings.HasPrefix(row, " ↑/↓ choose") {
		t.Errorf("wide: %q", row)
	}

	row := strings.TrimSpace(p.Render(narrowWidth)[p.helpRow])
	if row != "enter open "+rowtext.GlyphSeparator+" esc close" {
		t.Errorf("narrow: %q", row)
	}
}

func TestHelp_OffersNothingForAnEmptyList(t *testing.T) {
	t.Parallel()

	p, _ := testPage(t)
	p.filter = "zzz"

	if text := screen(p); strings.Contains(text, "enter open") || !strings.Contains(text, "esc clear the filter") {
		t.Errorf("the help line is wrong in\n%s", text)
	}
}

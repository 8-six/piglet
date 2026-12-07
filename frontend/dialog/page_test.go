package dialog

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestPadAndCut(t *testing.T) {
	if got := PadRight("ab", 5); got != "ab   " {
		t.Errorf("PadRight = %q", got)
	}

	if got := PadRight("abcdef", 3); got != "abcdef" {
		t.Errorf("PadRight shortened a longer string: %q", got)
	}

	if got := PadLeft("ab", 5); got != "   ab" {
		t.Errorf("PadLeft = %q", got)
	}

	if got := Cut("abcdefgh", 5); ansi.StringWidth(got) != 5 || !strings.HasSuffix(got, style.Ellipsis) {
		t.Errorf("Cut = %q, want 5 cells ending in an ellipsis", got)
	}

	if got := Cut("abc", -2); got != "" && !strings.HasPrefix(got, style.Ellipsis) {
		t.Errorf("Cut with a negative width = %q", got)
	}
}

func TestFocusMark(t *testing.T) {
	var palette style.Palette

	if got := FocusMark(palette, true, false); got != GlyphFocus+" " {
		t.Errorf("focused = %q", got)
	}

	if got := FocusMark(palette, false, true); got != GlyphFocus+" " {
		t.Errorf("hovered = %q", got)
	}

	if got := FocusMark(palette, false, false); got != "  " {
		t.Errorf("idle = %q, want two spaces", got)
	}
}

func TestHighlightRow(t *testing.T) {
	palette := style.Palette{style.Primary: "#aa00ff", style.OnPrimary: "#ffffff", style.FgBase: "#cccccc"}

	idle := HighlightRow(palette, "row", 6, false, false)
	if idle != "row   " {
		t.Errorf("idle row = %q, want it padded and unpainted", idle)
	}

	focused := HighlightRow(palette, "row", 6, true, false)
	hovered := HighlightRow(palette, "row", 6, false, true)

	if ansi.Strip(focused) != "row   " || focused == idle {
		t.Errorf("focused row = %q, want the selection fill", focused)
	}

	if ansi.Strip(hovered) != "row   " || hovered == idle || hovered == focused {
		t.Errorf("hovered row = %q, want its own hover colour", hovered)
	}
}

func TestSectionHeaderAndKeyValue(t *testing.T) {
	var palette style.Palette

	head := ansi.Strip(SectionHeader(palette, "Title", 12))
	if !strings.HasPrefix(head, "Title "+style.SectionSeparator) || ansi.StringWidth(head) != 12 {
		t.Errorf("header = %q, want the title then a rule to 12 cells", head)
	}

	if got := ansi.Strip(KeyValue(palette, "Key", "value", 6)); got != "Key    value" {
		t.Errorf("KeyValue = %q", got)
	}
}

func TestValueLine(t *testing.T) {
	var palette style.Palette

	got := ansi.Strip(ValueLine(palette, "Label", "42", 20, style.FgBase))

	tail := strings.HasSuffix(strings.TrimRight(got, " "), "42")
	if !strings.Contains(got, "Label") || !tail || ansi.StringWidth(got) > 20 {
		t.Errorf("ValueLine = %q", got)
	}
}

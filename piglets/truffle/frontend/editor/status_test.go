package editor

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
)

func TestStatusRow_ChipUsesChipToken(t *testing.T) {
	palette := style.Palette{
		style.Chip: "#a798d7", style.OnPrimary: "#1c1b22",
		style.TextMuted: "#b9b7c4", style.TextSubtle: "#9693a3", style.Separator: "#56546a",
	}

	row := StatusRow(palette, 100, []string{"pruned 4.5k"})

	plain := ansi.Strip(row)
	if !strings.Contains(plain, " pruned 4.5k ") {
		t.Fatalf("status chip = %q", plain)
	}

	if !strings.Contains(row, "\x1b[48;2;167;152;215m") {
		t.Fatalf("status chip lacks Chip background: %q", row)
	}

	if w := ansi.StringWidth(row); w > 100 {
		t.Fatalf("row width = %d", w)
	}
}

func TestStatusItems_SplitsAndDropsIcons(t *testing.T) {
	got := StatusItems([]string{"\x1b[1m★ pruned 4.5k\x1b[0m · ctx 3 ★ 4", "", "solo"})
	want := []Item{{Key: "pruned", Value: "4.5k"}, {Key: "ctx", Value: "3 · 4"}, {Key: "solo"}}

	if !slices.Equal(got, want) {
		t.Errorf("items = %+v", got)
	}

	if row := ansi.Strip(StatusRow(style.Palette{}, 14, []string{"pruned 4.5k", "ctx 3"})); strings.Contains(row, "ctx") {
		t.Errorf("an item that does not fit is shown: %q", row)
	}
}

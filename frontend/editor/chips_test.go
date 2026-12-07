package editor

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestChips(t *testing.T) {
	got := Chips("see [paste #1 +24 lines] and [paste #2]")
	if len(got) != 2 || got[0] != "paste #1" {
		t.Errorf("Chips = %v", got)
	}

	shown, more := FitChips([]string{"paste #1", "paste #2", "paste #3"}, 28)
	if len(shown) != 1 || more != 2 {
		t.Errorf("FitChips = %v, %d more", shown, more)
	}
}

func TestChipsLabelEachPasteMarker(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []string
	}{
		{"none", "plain text", []string{}},
		{"lines", "[paste #1 +24 lines]", []string{"paste #1"}},
		{"chars", "[paste #7 300 chars]", []string{"paste #7"}},
		{"bare", "[paste #2]", []string{"paste #2"}},
		{"not a marker", "[paste one]", []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Chips(tt.text); strings.Join(got, "|") != strings.Join(tt.want, "|") {
				t.Errorf("Chips = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFitChipsTruncatesLongNames(t *testing.T) {
	shown, more := FitChips([]string{"a-very-long-attachment-name"}, 40)

	cut := len(shown) == 1 && ansi.StringWidth(shown[0]) == maxChipName && strings.HasSuffix(shown[0], style.Ellipsis)
	if more != 0 || !cut {
		t.Errorf("FitChips = %q, %d more, want one name cut to %d cells", shown, more, maxChipName)
	}
}

func TestFitChipsLeavesRoomForTheMoreHint(t *testing.T) {
	labels := []string{"paste #1", "paste #2", "paste #3"}

	if shown, more := FitChips(labels, 100); len(shown) != 3 || more != 0 {
		t.Errorf("wide row: %q, %d more", shown, more)
	}

	if shown, more := FitChips(labels, 5); len(shown) != 0 || more != 3 {
		t.Errorf("narrow row: %q, %d more", shown, more)
	}
}

func TestChipRowPaintsChipsAndTheMoreHint(t *testing.T) {
	got := ansi.Strip(ChipRow(style.Palette{}, []string{"paste #1", "paste #2", "paste #3"}, 28))

	if want := " ≡ paste #1  2 more…"; got != want {
		t.Errorf("ChipRow = %q, want %q", got, want)
	}

	if got := ChipRow(style.Palette{}, nil, 28); got != "" {
		t.Errorf("ChipRow without chips = %q", got)
	}
}

func TestTextRowCountsTheChipRow(t *testing.T) {
	if got := TextRow("[paste #1]"); got != 1 {
		t.Errorf("TextRow with a chip = %d, want 1", got)
	}

	if got := TextRow("plain"); got != 0 {
		t.Errorf("TextRow without chips = %d, want 0", got)
	}
}

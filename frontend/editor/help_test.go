package editor

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestStatusItemsDropIcons(t *testing.T) {
	items := StatusItems([]string{"\x1b[32mClaude Team · 5h 3% ↻4h · 7d 3% ↻5d\x1b[0m"})
	if len(items) != 3 || items[1].Key != "5h" || items[1].Value != "3% · 4h" {
		t.Errorf("items = %+v", items)
	}
}

func TestHelpRowTruncates(t *testing.T) {
	palette := style.Palette{}
	wide := ansi.Strip(HelpRow(palette, 80, []string{"Claude Team · 5h 3%"}, Ready))

	if !strings.Contains(wide, "ctrl+j newline") || strings.Contains(wide, "↻") {
		t.Errorf("wide row = %q", wide)
	}

	for width := range 80 {
		if got := ansi.StringWidth(HelpRow(palette, width, []string{"Claude Team · 5h 3%"}, Working)); got > width {
			t.Fatalf("width %d: row is %d cells", width, got)
		}
	}
}

func TestHelpRowKeepsHintsByRank(t *testing.T) {
	var palette style.Palette

	tests := []struct {
		name  string
		width int
		want  string
		state State
	}{
		{"wide", 90, "enter send • ctrl+j newline • ctrl+p commands • ? keys • ctrl+c clear • ctrl+d quit", Ready},
		{"drafting has no quit", 90, "enter send • ctrl+j newline • ctrl+p commands • ? keys • ctrl+c clear", Drafting},
		{"drops quit first", 70, "enter send • ctrl+j newline • ctrl+p commands • ? keys • ctrl+c clear", Ready},
		{"drops clear then newline", 22, "enter send • ? keys", Ready},
		{"only send", 10, "enter send", Ready},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ansi.Strip(HelpRow(palette, tt.width, nil, tt.state))
			if got != tt.want {
				t.Errorf("HelpRow = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestHintsByState(t *testing.T) {
	keysOf := func(state State) string {
		keys := make([]string, 0, 8)

		for _, hint := range Hints(state) {
			keys = append(keys, hint.Key)
		}

		return strings.Join(keys, " ")
	}

	tests := []struct {
		state State
		want  string
	}{
		{Ready, "enter ctrl+j ctrl+p ? ctrl+c ctrl+d"},
		{Drafting, "enter ctrl+j ctrl+p ? ctrl+c"},
		{Working, "esc enter ctrl+j ctrl+p ? ctrl+c"},
	}

	for _, tt := range tests {
		if got := keysOf(tt.state); got != tt.want {
			t.Errorf("state %d hints = %q, want %q", tt.state, got, tt.want)
		}
	}
}

func TestStatusItemsSplitOnBulletsAndDots(t *testing.T) {
	tests := []struct {
		name     string
		statuses []string
		want     []Item
	}{
		{"none", nil, nil},
		{"dot", []string{"5h 3% · 7d 9%"}, []Item{{"5h", "3%"}, {"7d", "9%"}}},
		{"bullet", []string{"a 1 • b 2"}, []Item{{"a", "1"}, {"b", "2"}}},
		{"key only", []string{"ready"}, []Item{{"ready", ""}}},
		{"two statuses", []string{"a 1", "b 2"}, []Item{{"a", "1"}, {"b", "2"}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := StatusItems(tt.statuses)
			if len(got) != len(tt.want) {
				t.Fatalf("items = %+v, want %+v", got, tt.want)
			}

			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("item %d = %+v, want %+v", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestHelpRowPutsStatusesBeforeHints(t *testing.T) {
	got := ansi.Strip(HelpRow(style.Palette{}, 80, []string{"5h 3%"}, Drafting))

	if want := "5h 3% • enter send • ctrl+j newline • ctrl+p commands"; !strings.HasPrefix(got, want) {
		t.Errorf("HelpRow = %q, want prefix %q", got, want)
	}
}

func TestFitHintsKeepsLowerRanksFirst(t *testing.T) {
	hints := []Hint{{"a", "one", 3}, {"b", "two", 0}, {"c", "three", 1}}

	// "b two" is 5 cells, "c three" 7 and a 3-cell separator joins them: 15 leaves "a one" out.
	got := fitHints(hints, 15, 0, 3)
	want := []bool{false, true, true}

	for i := range want {
		if got[i] != want[i] {
			t.Errorf("keep = %v, want %v", got, want)

			break
		}
	}
}

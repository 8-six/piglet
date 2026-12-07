package chat

import (
	"strings"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

func TestFitIgnoresTrailingPadding(t *testing.T) {
	tests := []struct {
		name string
		row  string
		want string
	}{
		{name: "padding only", row: "abc      ", want: "abc  "},
		{name: "text overflows", row: "abcdefgh", want: "abcd…"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fit(tt.row, 5); got != tt.want {
				t.Errorf("fit(%q) = %q, want %q", tt.row, got, tt.want)
			}
		})
	}
}

func TestClickRowsAreTheHeaderOfACardWithABodyAndItsHint(t *testing.T) {
	card := fe.ToolCard{Name: "x", Output: "a"}
	lines := []string{"head", "  body", "  " + clickMarker}

	got := clickRows(card, lines)
	if len(got) != 2 || got[0] != 0 || got[1] != 2 {
		t.Errorf("clickRows = %v, want [0 2]", got)
	}

	if got := clickRows(fe.ToolCard{Name: "x"}, []string{"head"}); len(got) != 0 {
		t.Errorf("a card without a body toggles on %v", got)
	}

	if got := clickRows(fe.Lines{}, lines); len(got) != 0 {
		t.Errorf("a notice toggles on %v", got)
	}
}

func TestLongToolBodyEndsInAnExpandHint(t *testing.T) {
	var c Chat

	card := fe.ToolCard{Name: "other", Status: fe.ToolDone, Output: manyLines(40)}
	c.Apply(fe.Op{Kind: fe.Insert, ID: "t", Node: card})

	text := plain(c.Render(80, 100))
	if !strings.Contains(text, "(30 lines hidden) "+clickMarker) {
		t.Errorf("collapsed card: %q", text)
	}

	c.Toggle("t")

	if text = plain(c.Render(80, 100)); strings.Contains(text, clickMarker) {
		t.Errorf("an expanded card keeps its hint: %q", text)
	}
}

func TestToolIconDiffersPerFinishedStatus(t *testing.T) {
	var c Chat

	done, failed, running := c.toolIcon(fe.ToolDone), c.toolIcon(fe.ToolError), c.toolIcon(fe.ToolRunning)
	if done == failed || done == running || failed == running {
		t.Errorf("icons done %q, error %q, running %q must differ", done, failed, running)
	}

	if c.toolIcon(fe.ToolPending) != running {
		t.Error("a pending call and a running one draw different icons")
	}
}

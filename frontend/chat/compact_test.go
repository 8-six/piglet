package chat

import (
	"strings"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
)

func manyLines(n int) string {
	rows := make([]string, n)
	for i := range rows {
		rows[i] = "row"
	}

	return strings.Join(rows, "\n")
}

func plain(rows []string) string { return ansi.Strip(strings.Join(rows, "\n")) }

func TestCompactCardStepsThroughLevels(t *testing.T) {
	var c Chat

	c.Apply(fe.Op{Kind: fe.Insert, ID: "c", Node: fe.ToolCard{
		Name: "read", Status: fe.ToolDone, Output: manyLines(30), Arguments: map[string]any{"path": "main.go"},
	}})

	tests := []struct {
		name       string
		wantRows   int
		wantHint   bool
		wantHeader string
	}{
		{name: "collapsed", wantRows: 1, wantHeader: "View main.go · 30 lines"},
		{name: "cut", wantRows: 1 + 1 + 10 + 1, wantHint: true},
		{name: "full", wantRows: 1 + 1 + 30},
		{name: "back to the header", wantRows: 1},
	}

	for i, tt := range tests {
		if i > 0 {
			c.Toggle("c")
		}

		got := c.Render(80, 60)
		text := plain(got)

		if rows := strings.Count(strings.TrimRight(text, "\n "), "\n") + 1; rows != tt.wantRows {
			t.Errorf("%s: %d rows, want %d\n%s", tt.name, rows, tt.wantRows, text)
		}

		if strings.Contains(text, clickMarker) != tt.wantHint {
			t.Errorf("%s: hint = %v, want %v", tt.name, !tt.wantHint, tt.wantHint)
		}

		if tt.wantHeader != "" && !strings.Contains(text, tt.wantHeader) {
			t.Errorf("%s: header missing %q in\n%s", tt.name, tt.wantHeader, text)
		}
	}
}

func TestCompactErrorStartsOpenAndFullLookKeepsTheOldCard(t *testing.T) {
	failed := fe.ToolCard{
		Name: "bash", Status: fe.ToolError, Output: "boom", Arguments: map[string]any{"command": "make"},
	}

	var compact Chat

	compact.Apply(fe.Op{Kind: fe.Insert, ID: "e", Node: failed})

	if text := plain(compact.Render(80, 20)); !strings.Contains(text, "boom") || !strings.Contains(text, "exit") &&
		!strings.Contains(text, "failed") {
		t.Errorf("an error card must show its body and failure, got\n%s", text)
	}

	var full Chat

	full.SetLook(Look{Full: true})
	full.Apply(fe.Op{Kind: fe.Insert, ID: "e", Node: fe.ToolCard{
		Name: "bash", Status: fe.ToolDone, Output: "fine", Arguments: map[string]any{"command": "ls"},
	}})

	if text := plain(full.Render(80, 20)); !strings.Contains(text, "fine") || strings.Contains(text, " · ok") {
		t.Errorf("full look must keep the body and no summary, got\n%s", text)
	}
}

func TestCompactEditShowsDiffStat(t *testing.T) {
	var c Chat

	c.Apply(fe.Op{Kind: fe.Insert, ID: "d", Node: fe.ToolCard{
		Name: "edit", Status: fe.ToolDone, Arguments: map[string]any{"path": "foo.go"},
		Diff: &fe.Diff{Text: "+a\n+b\n-c"},
	}})

	if text := plain(c.Render(80, 10)); !strings.Contains(text, "Edit foo.go +2 −1") {
		t.Errorf("edit header lacks the diff stat:\n%s", text)
	}
}

func TestSpinnerReplacesTheIconOfARunningCard(t *testing.T) {
	var c Chat

	c.SetSpinner("S")
	c.Apply(fe.Op{Kind: fe.Insert, ID: "r", Node: fe.ToolCard{
		Name: "bash", Status: fe.ToolRunning, Arguments: map[string]any{"command": "sleep 9"},
	}})

	if text := plain(c.Render(80, 10)); !strings.HasPrefix(strings.TrimSpace(text), "S Bash sleep 9") {
		t.Errorf("running card = %q", text)
	}

	c.SetSpinner("T")

	if text := plain(c.Render(80, 10)); !strings.HasPrefix(strings.TrimSpace(text), "T Bash") {
		t.Errorf("spinner frame not redrawn: %q", text)
	}
}

func TestImageChipsReplaceThePathInUserMessages(t *testing.T) {
	path := "/tmp/pi-clipboard-123e4567-e89b-12d3-a456-426614174000.png"

	tests := []struct {
		name string
		look Look
		want string
	}{
		{name: "on", look: Look{ImageBlocks: true}, want: "see ▣ image #1 now"},
		{name: "off keeps the path", look: Look{}, want: "see " + path + " now"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var c Chat

			c.SetLook(tt.look)
			c.Apply(fe.Op{Kind: fe.Insert, ID: "u", Node: user("see " + path + " now")})

			if text := strings.Join(strings.Fields(plain(c.Render(120, 10))), " "); !strings.Contains(text, tt.want) &&
				!strings.Contains(strings.ReplaceAll(text, " ", " "), tt.want) {
				t.Errorf("render = %q, want it to contain %q", text, tt.want)
			}
		})
	}
}

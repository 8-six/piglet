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

func TestExtensionCardBodyShowsInCompactLook(t *testing.T) {
	var c Chat
	c.Apply(fe.Op{Kind: fe.Insert, ID: "compress", Node: fe.ToolCard{
		Name: "crush_compress", Status: fe.ToolDone,
		Arguments: map[string]any{"summary": "kept the paths"},
		Result:    []string{"kept the paths", "Compressed the output of 2 tool call(s)"},
	}})

	text := plain(c.Render(80, 20))
	for _, want := range []string{"kept the paths", "Compressed the output of 2 tool call(s)"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in %s", want, text)
		}
	}

	if strings.Contains(text, "└─") {
		t.Errorf("compact card shows argument tree: %s", text)
	}
}

package chat

import (
	"strings"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

func TestTargetFindsHeaderAndHint(t *testing.T) {
	var c Chat

	c.SetLook(Look{Full: true})

	out := make([]string, 30)
	for i := range out {
		out[i] = "line"
	}

	c.Apply(fe.Op{Kind: fe.Insert, ID: "card", Node: fe.ToolCard{
		Name: "bash", Status: fe.ToolDone, Output: strings.Join(out, "\n"),
	}})
	rows := c.Render(80, 30)

	var hint int

	for i, row := range rows {
		if strings.Contains(row, clickMarker) {
			hint = i
		}
	}

	tests := []struct {
		name string
		row  int
		want bool
	}{
		{name: "header", row: 0, want: true},
		{name: "gap under the header", row: 1, want: false},
		{name: "body", row: 3, want: false},
		{name: "hint", row: hint, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, ok := c.Target(tt.row)
			if ok != tt.want || (ok && id != "card") {
				t.Errorf("Target(%d) = %q, %v, want ok %v", tt.row, id, ok, tt.want)
			}
		})
	}
}

func TestSetHoverReportsChange(t *testing.T) {
	var c Chat

	if !c.SetHover("a") || c.SetHover("a") || !c.SetHover("") {
		t.Error("SetHover must report true only when the hovered entry changes")
	}
}

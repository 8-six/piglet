package ctxwindow

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

func viewSample() Data {
	return Data{
		Model: "gpt", Window: 272_000, Used: 127_100, Buffer: 16_384,
		Categories: []Category{
			{
				ID: "system", Label: "System Prompt", Tokens: 10_000,
				Preview: []Item{{Title: "System prompt", Tokens: 10_000, Excerpt: "You are\nhelpful"}},
			},
			{ID: "user", Label: "User messages", Tokens: 20_000},
			{
				ID: "output", Label: "Tool output", Tokens: 97_100,
				Children: []Child{{Label: "read", Tokens: 60_000}, {Label: "bash", Tokens: 37_100}},
			},
		},
	}
}

func viewOf(grid string) *View {
	v := &View{Data: viewSample(), Grid: grid}
	v.Open()

	return v
}

func plain(b dialog.Block) string { return ansi.Strip(strings.Join(b.Lines, "\n")) }

func TestContextRender(t *testing.T) {
	tests := []struct {
		name string
		grid string
		want []string
		not  []string
	}{
		{"blocks", "blocks", []string{
			"Context", "127.1k/272k (47%)", "System Prompt", "Tool output", "read", "Auto-compact buffer",
			"Map", "█", "One cell is about", "Free space", "Model gpt",
		}, []string{"Token counts are approximate", "Percentages are relative"}},
		{"compact", "compact", []string{"System Prompt", "█", "Free space"}, nil},
		{"off", "off", []string{"System Prompt", "Auto-compact buffer"}, []string{"Map", "One cell", "Free space"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := viewOf(tt.grid)
			out := plain(v.Render(style.Palette{}, area(140, 60), -1))

			for _, want := range tt.want {
				if !strings.Contains(out, want) {
					t.Errorf("missing %q in\n%s", want, out)
				}
			}

			for _, not := range tt.not {
				if strings.Contains(out, not) {
					t.Errorf("unexpected %q in\n%s", not, out)
				}
			}
		})
	}
}

func TestContextHeightFollowsContent(t *testing.T) {
	short := viewOf("off")
	short.Data = Data{
		Window: 1000, Used: 100, Categories: []Category{{ID: "user", Label: "User messages", Tokens: 100}},
	}

	if got := len(short.Render(style.Palette{}, area(120, 60), -1).Lines); got >= 30 {
		t.Errorf("a short body drew %d lines", got)
	}

	if got := len(viewOf("blocks").Render(style.Palette{}, area(120, 20), -1).Lines); got > 20 {
		t.Errorf("drew %d lines in a 20-row screen", got)
	}
}

func TestContextEmptyAndSmall(t *testing.T) {
	v := &View{}
	v.Open()

	if out := plain(v.Render(style.Palette{}, area(100, 28), -1)); !strings.Contains(out, "No context data yet") {
		t.Errorf("empty overlay: %s", out)
	}

	small := viewOf("blocks")
	for _, line := range small.Render(style.Palette{}, area(60, 20), -1).Lines {
		if ansi.StringWidth(line) > 60 {
			t.Errorf("line wider than the screen: %q", ansi.Strip(line))
		}
	}
}

// area is a test pane width cells wide and rows tall, set at the left edge.
func area(w, h int) dialog.Area { return dialog.Area{W: w, Rows: h} }

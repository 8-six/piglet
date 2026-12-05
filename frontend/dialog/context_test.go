package dialog

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/contextdata"
	"github.com/8-six/pig-crush/frontend/style"
)

func contextSample() contextdata.Data {
	return contextdata.Data{
		Model: "gpt", Window: 272_000, Used: 127_100, Buffer: 16_384,
		Categories: []contextdata.Category{
			{
				ID: "system", Label: "System Prompt", Tokens: 10_000,
				Preview: []contextdata.Item{{Title: "System prompt", Tokens: 10_000, Excerpt: "You are\nhelpful"}},
			},
			{ID: "user", Label: "User messages", Tokens: 20_000},
			{
				ID: "output", Label: "Tool output", Tokens: 97_100,
				Children: []contextdata.Child{{Label: "read", Tokens: 60_000}, {Label: "bash", Tokens: 37_100}},
			},
		},
	}
}

func contextView(grid string) *ContextView {
	v := &ContextView{Data: contextSample(), Grid: grid}
	v.Open()

	return v
}

func plain(b Block) string { return ansi.Strip(strings.Join(b.Lines, "\n")) }

func TestContextRender(t *testing.T) {
	tests := []struct {
		name string
		grid string
		want []string
		not  []string
	}{
		{"blocks", "blocks", []string{
			"Context", "127.1k/272k (47%)", "System Prompt", "Tool output", "read", "Free space", "Auto-compact buffer",
			"Map", "█", "░", "▞", "One cell is about", "Token counts are approximate",
		}, nil},
		{"compact", "compact", []string{"System Prompt", "░"}, nil},
		{"off", "off", []string{"System Prompt", "Free space"}, []string{"Map", "One cell"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := contextView(tt.grid)
			out := plain(v.Render(style.Palette{}, 140, 60, -1))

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

func TestContextRowsAreAligned(t *testing.T) {
	out := plain(contextView("off").Render(style.Palette{}, 120, 40, -1))

	var ends []int

	for line := range strings.SplitSeq(out, "\n") {
		if strings.Contains(line, "System Prompt") || strings.Contains(line, "Free space") {
			ends = append(ends, ansi.StringWidth(line))
		}
	}

	if len(ends) != 2 || ends[0] != ends[1] {
		t.Errorf("row widths = %v, want equal", ends)
	}
}

func TestContextKeys(t *testing.T) {
	v := contextView("blocks")

	if act, _ := v.Key("\x1b[B"); act != ContextNone || v.Focus != 1 {
		t.Errorf("down: focus = %d", v.Focus)
	}

	v.Key("\r")

	if !v.Preview || v.Focus != 1 {
		t.Errorf("enter: preview = %v", v.Preview)
	}

	if act, _ := v.Key("\x7f"); act != ContextNone || v.Preview {
		t.Error("backspace should go back to the list")
	}

	v.Key("w")

	if v.Basis != contextdata.OfContent {
		t.Error("w should switch to content percentages")
	}

	v.Key("z")

	if !v.Zoom {
		t.Error("z should zoom")
	}
}

func TestContextActions(t *testing.T) {
	tests := map[string]ContextAction{"c": ContextCopy, "r": ContextRefresh, "\x1b": ContextClose, "q": ContextClose}

	for key, want := range tests {
		v := contextView("blocks")

		if act, taken := v.Key(key); act != want || !taken {
			t.Errorf("%q = %v, want %v", key, act, want)
		}
	}

	if _, taken := contextView("blocks").Key("\x03"); taken {
		t.Error("ctrl+c must reach PiG")
	}
}

func TestContextEscLeavesThePreviewFirst(t *testing.T) {
	v := contextView("blocks")
	v.Key("\r")

	if act, _ := v.Key("\x1b"); act != ContextNone || v.Preview {
		t.Errorf("esc on the preview = %v, preview %v", act, v.Preview)
	}

	if act, _ := v.Key("\x1b"); act != ContextClose {
		t.Errorf("esc on the list = %v", act)
	}
}

func TestContextPreviewShowsItems(t *testing.T) {
	v := contextView("blocks")
	v.Choose(0)

	out := plain(v.Render(style.Palette{}, 120, 40, -1))
	for _, want := range []string{"System Prompt", "Largest items", "You are", "helpful"} {
		if !strings.Contains(out, want) {
			t.Errorf("preview lacks %q:\n%s", want, out)
		}
	}
}

func TestContextRowsAreClickable(t *testing.T) {
	block := contextView("blocks").Render(style.Palette{}, 120, 40, -1)
	if block.List == nil {
		t.Fatal("no list hit")
	}

	for i, id := range block.List.Rows {
		if id == "1" {
			line := ansi.Strip(block.Lines[block.List.Top+i])
			if !strings.Contains(line, "User messages") {
				t.Errorf("row of category 1 is %q", line)
			}

			return
		}
	}

	t.Error("category 1 has no row")
}

func TestContextEmptyAndSmall(t *testing.T) {
	v := &ContextView{}
	v.Open()

	if out := plain(v.Render(style.Palette{}, 100, 28, -1)); !strings.Contains(out, "No context data yet") {
		t.Errorf("empty overlay: %s", out)
	}

	small := contextView("blocks")
	for _, line := range small.Render(style.Palette{}, 60, 20, -1).Lines {
		if ansi.StringWidth(line) > 60 {
			t.Errorf("line wider than the screen: %q", ansi.Strip(line))
		}
	}
}

func TestOpensContext(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{"\x1b[99;6u", true}, {"\x1b[67;6u", true}, {"\x1b[99;5u", false}, {"\x03", false}, {"c", false},
	}

	for _, tt := range tests {
		if got := OpensContext(tt.input); got != tt.want {
			t.Errorf("OpensContext(%q) = %v, want %v", tt.input, got, tt.want)
		}
	}
}

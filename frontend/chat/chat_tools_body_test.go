package chat

import (
	"strconv"
	"strings"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
)

func TestToolBodyPrefersRenderedResult(t *testing.T) {
	tests := []struct {
		name string
		card fe.ToolCard
		want []string
	}{
		{name: "output only", card: fe.ToolCard{Output: "a\nb\n"}, want: []string{"a", "b"}},
		{
			name: "rendered result wins",
			card: fe.ToolCard{Output: "raw", Result: []string{"1  x", "2  y"}},
			want: []string{"1  x", "2  y"},
		},
		{name: "empty result falls back", card: fe.ToolCard{Output: "raw", Result: []string{}}, want: []string{"raw"}},
		{name: "nothing", card: fe.ToolCard{}, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := toolBody(tt.card)
			if strings.Join(got, "|") != strings.Join(tt.want, "|") {
				t.Errorf("toolBody = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBashCardDoesNotCountPiGTimingFooter(t *testing.T) {
	output := make([]string, 30)
	for i := range output {
		output[i] = strconv.Itoa(i + 1)
	}

	result := append(append([]string{}, output...), "", "\x1b[2mTook 0.0s\x1b[0m")
	card := fe.ToolCard{
		Name: "bash", Status: fe.ToolDone, Arguments: map[string]any{"command": "seq 1 30"},
		Output: strings.Join(output, "\n") + "\n", Result: result,
	}

	var c Chat
	c.SetLook(Look{Full: true})

	rows := c.toolLines("bash", card, 80)
	if len(rows) != 14 {
		t.Fatalf("rows = %q, want header, gap, 10 output rows and hint", rows)
	}

	for i := range 10 {
		if got := strings.TrimSpace(ansi.Strip(rows[i+3])); got != output[i] {
			t.Errorf("row %d = %q, want %q", i+1, got, output[i])
		}
	}

	if got := ansi.Strip(rows[13]); !strings.Contains(got, "… (20 lines hidden) [click or space to expand]") {
		t.Errorf("hint = %q, want 20 hidden lines", got)
	}

	card.Expanded = true

	rows = c.toolLines("bash", card, 80)
	if len(rows) != 33 {
		t.Fatalf("expanded rows = %q, want header, arguments, gap and 30 output rows", rows)
	}

	for i, want := range output {
		if got := strings.TrimSpace(ansi.Strip(rows[i+3])); got != want {
			t.Errorf("expanded row %d = %q, want %q", i+1, got, want)
		}
	}
}

func TestBashCardKeepsCustomRendererRows(t *testing.T) {
	card := fe.ToolCard{Name: "bash", Output: "actual\n", Result: []string{"custom", "", "Took 1s"}}
	if got := toolBody(card); strings.Join(got, "|") != "custom||Took 1s" {
		t.Errorf("body = %q, want all custom rows", got)
	}
}

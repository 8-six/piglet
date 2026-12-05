package chat

import (
	"strings"
	"testing"
	"time"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{0, "0s"},
		{3 * time.Second, "3s"},
		{65 * time.Second, "1m 5s"},
		{2*time.Hour + 3*time.Minute, "2h 3m"},
	}

	for _, tt := range tests {
		if got := formatDuration(tt.d); got != tt.want {
			t.Errorf("formatDuration(%v) = %q, want %q", tt.d, got, tt.want)
		}
	}
}

func user(text string) fe.Node { return fe.MarkdownText{Role: fe.RoleUser, Text: text} }

func TestRenderStartsAtTheTopAndSkipsBanner(t *testing.T) {
	var c Chat

	c.Apply(fe.Op{Kind: fe.Insert, ID: "banner", Node: fe.Lines{Lines: []string{"logo"}}})
	c.Apply(fe.Op{Kind: fe.Insert, ID: "u1", Index: 1, Node: user("hello")})

	rows := c.Render(40, 20)
	if len(rows) == 0 || !strings.Contains(rows[0], "hello") {
		t.Fatalf("rows = %q, want the user message first", rows)
	}
}

func TestRenderFollowsTheBottomUntilScrolledUp(t *testing.T) {
	var c Chat

	for i := range 30 {
		id := string(rune('a' + i))
		c.Apply(fe.Op{Kind: fe.Insert, ID: id, Index: i, Node: user(id + "-msg")})
	}

	rows := c.Render(40, 10)
	if !strings.Contains(strings.Join(rows, "\n"), string(rune('a'+29))+"-msg") {
		t.Fatalf("following view misses the newest message: %q", rows)
	}

	c.Scroll(-1000)

	rows = c.Render(40, 10)
	if !strings.Contains(rows[0], "a-msg") {
		t.Errorf("scrolled view starts with %q, want the first message", rows[0])
	}
}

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

func TestToolTitleAndTodoHeader(t *testing.T) {
	tests := []struct{ name, got, want string }{
		{"read", toolTitle("read"), "View"},
		{"find", toolTitle("find"), "Glob"},
		{"own", toolTitle("lsp_outline"), "Lsp Outline"},
		{"plain", toolTitle("bash"), "Bash"},
		{"todo", todoParams([]any{
			map[string]any{"content": "a", "status": "completed"},
			map[string]any{"content": "b", "status": "in_progress", "activeForm": "Doing b"},
		}), "1/2 · Doing b"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("got %q, want %q", tt.got, tt.want)
			}
		})
	}
}

func TestHandleKeyScrollsOnEveryPageKeyForm(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  bool // the key was taken
		up    bool // the view left the bottom
	}{
		{name: "legacy", input: "\x1b[5~", want: true, up: true},
		{name: "kitty modifier", input: "\x1b[5;1~", want: true, up: true},
		{name: "kitty keypad", input: "\x1b[57421u", want: true, up: true},
		{name: "kitty event", input: "\x1b[5;1:1~", want: true, up: true},
		{name: "release is swallowed", input: "\x1b[5;1:3~", want: true},
		{name: "down alone stays", input: "\x1b[6~", want: true},
		{name: "ctrl+home is the editor's", input: "\x1b[1;5H", want: false},
		{name: "arrow", input: "\x1b[A", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var c Chat

			for i := range 30 {
				c.Apply(fe.Op{Kind: fe.Insert, ID: strings.Repeat("a", i+1), Index: i, Node: user("line")})
			}

			c.Render(40, 10)

			if got := c.HandleKey(tt.input); got != tt.want {
				t.Errorf("HandleKey = %v, want %v", got, tt.want)
			}

			if c.view.detached != tt.up {
				t.Errorf("detached = %v, want %v", c.view.detached, tt.up)
			}
		})
	}
}

func TestWorkingRowSitsUnderTheLastMessage(t *testing.T) {
	var c Chat

	c.Apply(fe.Op{Kind: fe.Insert, ID: "u1", Node: user("hello")})
	c.SetWorking("busy")

	rows := c.Render(40, 20)
	if last := rows[len(rows)-1]; !strings.HasSuffix(last, "busy") {
		t.Errorf("rows = %q, want the indicator last", rows)
	}

	c.SetWorking("")

	if rows = c.Render(40, 20); strings.Contains(strings.Join(rows, "\n"), "busy") {
		t.Errorf("indicator stays when idle: %q", rows)
	}
}

func TestPressJumpsToTheEnds(t *testing.T) {
	var c Chat

	for i := range 30 {
		c.Apply(fe.Op{Kind: fe.Insert, ID: strings.Repeat("a", i+1), Index: i, Node: user("line")})
	}

	c.Render(40, 10)
	c.Press(KeyTop)

	if !c.view.detached || c.view.offset != 0 {
		t.Errorf("top: detached %v, offset %d", c.view.detached, c.view.offset)
	}

	c.Press(KeyBottom)

	if c.view.detached {
		t.Error("bottom still detached")
	}
}

func TestTurnFigures(t *testing.T) {
	tests := []struct {
		name  string
		usage fe.TurnUsage
		want  string
	}{
		{
			"everything",
			fe.TurnUsage{Input: 3900, Output: 275, CacheRead: 52_000, Duration: 12 * time.Second},
			"in 12s · 22.9 tok/s · in 3.9k · out 275 · cache 93%",
		},
		{"only the time", fe.TurnUsage{Duration: 0}, "in 0s"},
		{"too short for a speed", fe.TurnUsage{Output: 5, Duration: 50 * time.Millisecond}, "in 0s · out 5"},
		{"no cache read", fe.TurnUsage{Input: 100, Duration: time.Second}, "in 1s · in 100 · cache 0%"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := strings.Join(turnFigures(&tt.usage), " · "); got != tt.want {
				t.Errorf("figures = %q, want %q", got, tt.want)
			}
		})
	}
}

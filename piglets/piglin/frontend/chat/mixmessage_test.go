package chat

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/style"
)

func TestMixMessages_BarAndFooter(t *testing.T) {
	c := Chat{models: map[string]Model{"a": {Provider: "p", Name: "m"}}}
	turn := fe.AssistantTurn{TurnUsage: &fe.TurnUsage{Output: 5, Input: 3100}}

	if got := plainText(c.mixUser("hello", 40)); !strings.Contains(got, style.BorderThin+" hello") {
		t.Errorf("user = %q", got)
	}

	if got := plainText(c.mixAssistant("hello", 40)); strings.TrimSpace(got) != "hello" {
		t.Errorf("assistant = %q", got)
	}

	for id, want := range map[string]string{
		"a": "  p/m · <1s · 3.1k in · 5 out", "stored": "  <1s · 3.1k in · 5 out",
	} {
		if got := plainText(c.turnFooter(&entry{id: id}, turn, 60)); !strings.HasPrefix(got, want) {
			t.Errorf("footer = %q", got)
		}
	}

	if c.turnFooter(&entry{}, fe.AssistantTurn{}, 60) != nil {
		t.Error("no usage has a footer")
	}

	if got := plainText([]string{ModelSpec(style.Palette{}, "x", "y/z")}); got != "x/y/z" {
		t.Errorf("spec = %q", got)
	}
}

func TestMixUser_KeepsLinesAndIndents(t *testing.T) {
	c := Chat{}

	got := plainText(c.mixUser("def f(x):\n    return *x*\n\n- end\n```go\nx := 1\n```\nafter", 40))

	rows := strings.Split(got, "\n")
	for i := range rows {
		rows[i] = strings.TrimRight(rows[i], " ")
	}

	want := "│ def f(x):\n│     return *x*\n│\n│ - end\n│\n│   go\n│   x := 1\n│\n│ after"
	if got = strings.Join(rows, "\n"); got != want {
		t.Errorf("user =\n%s\nwant\n%s", got, want)
	}
}

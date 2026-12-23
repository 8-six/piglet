package chat

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/style"
)

func TestMixMessages_PromptMarkerAndFooter(t *testing.T) {
	c := Chat{footer: fe.Footer{Provider: "p", Model: "m"}}

	if got := plainText(c.mixUser("hello", 40)); !strings.Contains(got, "› hello") {
		t.Errorf("user = %q", got)
	}

	if got := plainText(c.mixAssistant("hello", 40)); strings.TrimSpace(got) != "hello" {
		t.Errorf("assistant = %q", got)
	}

	if got := plainText(c.turnFooter("", &fe.TurnUsage{Output: 5}, 60)); !strings.Contains(got, "p/m") {
		t.Errorf("footer = %q", got)
	}

	if c.turnFooter("", nil, 60) != nil {
		t.Error("no usage has a footer")
	}

	if got := plainText([]string{ModelSpec(style.Palette{}, "x", "y/z")}); got != "y/z" {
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

	want := " › def f(x):\n       return *x*\n\n   - end\n\n     go\n     x := 1\n\n   after"
	if got = strings.Join(rows, "\n"); got != want {
		t.Errorf("user =\n%s\nwant\n%s", got, want)
	}
}

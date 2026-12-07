package chat

import (
	"strings"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestMessageBlocksShareOneHeaderShape(t *testing.T) {
	var c Chat

	c.Apply(fe.Op{Kind: fe.Insert, ID: "u", Index: 0, Node: user("hi")})
	c.Apply(fe.Op{Kind: fe.Insert, ID: "a", Index: 1, Node: fe.MarkdownText{Role: fe.RoleAssistant, Text: "hello"}})
	c.Apply(fe.Op{Kind: fe.Insert, ID: "t", Index: 2, Node: fe.ToolCard{Name: "bash", Status: fe.ToolDone}})

	rows := make([]string, 0, 12)
	for _, row := range c.Render(60, 20) {
		rows = append(rows, ansi.Strip(row))
	}

	out := strings.Join(rows, "\n")
	for _, want := range []string{"│ User", "◇ Assistant", "✓ Bash"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing header %q in\n%s", want, out)
		}
	}
}

func TestBlockPutsTheRailBehindEveryBodyRow(t *testing.T) {
	got := block("head", []string{"a", "b"}, "| ")
	if strings.Join(got, "/") != "head/| a/| b" {
		t.Errorf("block = %q", got)
	}
}

func TestBlockHeaderIsIconLabelAndASpace(t *testing.T) {
	paint := func(_ style.Token, text string) string { return "<" + text + ">" }

	if got := blockHeader("*", "Bash", style.Info, paint); got != "* <Bash> " {
		t.Errorf("header = %q", got)
	}
}

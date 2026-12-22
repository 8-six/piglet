package chat

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestRender_WelcomesThenScrolls(t *testing.T) {
	c := Chat{}

	got := c.Render(60, 10)
	if len(got) != 9 || !strings.Contains(plainText(got), "Truffle") || c.Render(0, 10) != nil {
		t.Fatalf("welcome = %q", got)
	}

	for i, id := range []string{"a", "b", "c"} {
		c.Apply(fe.Op{Kind: fe.Insert, ID: id, Index: i, Node: fe.MarkdownText{Role: fe.RoleUser, Text: id}})
	}

	if got = c.Render(60, 3); len(got) != 3 || !strings.Contains(plainText(got), "c") {
		t.Errorf("bottom = %q", got)
	}
}

func TestViewport_StaysWhereScrolled(t *testing.T) {
	var v viewport

	v.scroll(-3, 20, 5)

	if v.top(20, 5) != 12 || v.top(40, 5) != 12 {
		t.Errorf("top = %d", v.top(40, 5))
	}

	v.scroll(99, 20, 5)

	if v.detached || v.top(40, 5) != 35 || maxOffset(3, 5) != 0 {
		t.Error("the bottom does not follow")
	}
}

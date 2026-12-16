package chat

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
)

func TestRenderStartsAtTheTopAndSkipsBanner(t *testing.T) {
	var c Chat

	c.Apply(fe.Op{Kind: fe.Insert, ID: "banner", Node: fe.Lines{Lines: []string{"logo"}}})
	c.Apply(fe.Op{Kind: fe.Insert, ID: "u1", Index: 1, Node: user("hello")})

	rows := c.Render(40, 20)
	if len(rows) < 2 || !strings.Contains(rows[0], "User") || !strings.Contains(rows[1], "hello") {
		t.Fatalf("rows = %q, want the user block first, header then text", rows)
	}
}

func user(text string) fe.Node { return fe.MarkdownText{Role: fe.RoleUser, Text: text} }

func TestRenderShowsNoticesMountedAfterStartupOnAnEmptyChat(t *testing.T) {
	var c Chat

	c.Apply(fe.Op{Kind: fe.Insert, ID: "banner", Node: fe.Lines{Lines: []string{"logo"}}})
	c.FinishStartup()
	c.Apply(fe.Op{Kind: fe.Insert, ID: "session", Index: 1, Node: fe.Lines{Lines: []string{"Session Info"}}})

	text := plain(c.Render(40, 20))
	if !strings.Contains(text, "Session Info") || strings.Contains(text, "logo") {
		t.Errorf("rows = %q, want the command output and not the banner", text)
	}

	if !c.Started() {
		t.Error("a visible command output does not start the chat")
	}

	c.Apply(fe.Op{Kind: fe.Update, ID: "banner", Node: fe.Lines{Lines: []string{"new logo"}}})

	if text = plain(c.Render(40, 20)); strings.Contains(text, "new logo") {
		t.Errorf("an updated startup notice drew: %q", text)
	}
}

func TestRenderSkipsTheBlankSpacerBeforeTheFirstMessage(t *testing.T) {
	var c Chat

	c.FinishStartup()
	c.Apply(fe.Op{Kind: fe.Insert, ID: "spacer", Node: fe.Lines{Lines: []string{""}}})

	if c.Started() {
		t.Error("a blank line starts the chat")
	}

	c.Apply(fe.Op{Kind: fe.Insert, ID: "u", Index: 1, Node: user("hi")})

	rows := c.Render(40, 20)
	if !strings.Contains(rows[0], "User") || !strings.Contains(rows[1], "hi") {
		t.Errorf("rows = %q, want the message at the top with no leading blank rows", plain(rows))
	}
}

func TestRenderKeepsToastsOutUntilSomethingElseDraws(t *testing.T) {
	var c Chat

	c.FinishStartup()
	c.Apply(fe.Op{Kind: fe.Insert, ID: "warn", Node: fe.Toast{Level: fe.ToastWarning, Text: "startup warning"}})

	if text := plain(c.Render(40, 20)); strings.Contains(text, "startup warning") {
		t.Errorf("a toast drew before any content: %q", text)
	}

	c.Apply(fe.Op{Kind: fe.Insert, ID: "u", Index: 1, Node: user("hi")})

	if text := plain(c.Render(40, 20)); !strings.Contains(text, "startup warning") || !strings.Contains(text, "hi") {
		t.Errorf("rows = %q, want the toast once the chat has content", text)
	}
}

func TestRenderOfNoSizeIsNothing(t *testing.T) {
	var c Chat

	c.Apply(fe.Op{Kind: fe.Insert, ID: "u", Node: user("hi")})

	if got := c.Render(0, 10); got != nil {
		t.Errorf("zero width = %q", got)
	}

	if got := c.Render(10, 0); got != nil {
		t.Errorf("zero height = %q", got)
	}
}

func TestRenderSeparatesEntriesWithOneBlankRow(t *testing.T) {
	var c Chat

	c.Apply(fe.Op{Kind: fe.Insert, ID: "a", Node: user("one")})
	c.Apply(fe.Op{Kind: fe.Insert, ID: "b", Index: 1, Node: user("two")})

	rows := c.Render(40, 20)
	if len(rows) != 5 || strings.TrimSpace(plain(rows[2:3])) != "" {
		t.Errorf("rows = %q, want header+text, a blank row, header+text", rows)
	}
}

func TestRenderFramesAnOverflowingListWithAScrollbar(t *testing.T) {
	var c Chat

	for i := range 10 {
		c.Apply(fe.Op{Kind: fe.Insert, ID: strings.Repeat("m", i+1), Index: i, Node: user("line")})
	}

	rows := c.Render(40, 5)
	if len(rows) != 5 {
		t.Fatalf("rows = %d, want the height 5", len(rows))
	}

	tall := c.Render(40, 200)
	if ansi.StringWidth(rows[0]) <= ansi.StringWidth(tall[0]) {
		t.Errorf("an overflowing list drew no scrollbar cell: %q vs %q", rows[0], tall[0])
	}
}

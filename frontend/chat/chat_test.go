package chat

import (
	"strings"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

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

func TestSpinnerReplacesTheIconOfARunningCard(t *testing.T) {
	var c Chat

	c.SetSpinner("S")
	c.Apply(fe.Op{Kind: fe.Insert, ID: "r", Node: fe.ToolCard{
		Name: "bash", Status: fe.ToolRunning, Arguments: map[string]any{"command": "sleep 9"},
	}})

	if text := plain(c.Render(80, 10)); !strings.HasPrefix(strings.TrimSpace(text), "S Bash sleep 9") {
		t.Errorf("running card = %q", text)
	}

	c.SetSpinner("T")

	if text := plain(c.Render(80, 10)); !strings.HasPrefix(strings.TrimSpace(text), "T Bash") {
		t.Errorf("spinner frame not redrawn: %q", text)
	}
}

func TestApplyInsertsUpdatesAndRemoves(t *testing.T) {
	var c Chat

	c.Apply(fe.Op{Kind: fe.Insert, ID: "a", Node: user("first")})
	c.Apply(fe.Op{Kind: fe.Insert, ID: "b", Index: 1, Node: user("second")})
	c.Apply(fe.Op{Kind: fe.Update, ID: "a", Node: user("changed")})

	text := plain(c.Render(40, 20))
	if !strings.Contains(text, "changed") || strings.Contains(text, "first") || !strings.Contains(text, "second") {
		t.Errorf("after an update: %q", text)
	}

	if strings.Index(text, "changed") > strings.Index(text, "second") {
		t.Errorf("an update moved the entry: %q", text)
	}

	c.Apply(fe.Op{Kind: fe.Remove, ID: "a"})

	if text = plain(c.Render(40, 20)); strings.Contains(text, "changed") || !strings.Contains(text, "second") {
		t.Errorf("after a remove: %q", text)
	}
}

func TestUpdateOfAnUnknownIDInserts(t *testing.T) {
	var c Chat

	c.Apply(fe.Op{Kind: fe.Update, ID: "new", Node: user("hello")})

	if text := plain(c.Render(40, 20)); !strings.Contains(text, "hello") {
		t.Errorf("rows = %q, want the inserted entry", text)
	}
}

func TestStartedIgnoresStartupNotices(t *testing.T) {
	var c Chat

	c.Apply(fe.Op{Kind: fe.Insert, ID: "banner", Node: fe.Lines{Lines: []string{"logo"}}})

	if c.Started() {
		t.Error("a startup notice counts as a started chat")
	}

	c.Apply(fe.Op{Kind: fe.Insert, ID: "u", Index: 1, Node: user("hi")})

	if !c.Started() {
		t.Error("a message does not start the chat")
	}
}

func TestSetLimitsChangesWhereCardsCollapse(t *testing.T) {
	var c Chat

	c.Apply(fe.Op{Kind: fe.Insert, ID: "t", Node: fe.ToolCard{Name: "other", Status: fe.ToolDone, Output: manyLines(30)}})

	if text := plain(c.Render(80, 60)); !strings.Contains(text, "(20 lines hidden)") {
		t.Errorf("default limit: %q", text)
	}

	c.SetLimits(3, 0)

	if text := plain(c.Render(80, 60)); !strings.Contains(text, "(27 lines hidden)") {
		t.Errorf("limit 3 not applied: %q", text)
	}
}

func TestFooterReturnsTheMountedNode(t *testing.T) {
	var c Chat

	if _, ok := c.Footer(); ok {
		t.Error("an empty chat has a footer")
	}

	c.Apply(fe.Op{Kind: fe.Insert, ID: "f", Node: fe.Footer{GitBranch: "m"}})

	if f, ok := c.Footer(); !ok || f.GitBranch != "m" {
		t.Errorf("Footer = %+v, %v", f, ok)
	}
}

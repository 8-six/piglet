package chat

import (
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

const (
	testError   = "#e57373"
	testWarning = "#d7a65f"
	testSuccess = "#7bc48a"
	testInfo    = "#8ab4f8"
	testText    = "#e2e0e8"
	testMuted   = "#b9b7c4"
	testSubtle  = "#9693a3"
	testSurface = "#30303d"
	testBorder  = "#8b87a1"
)

func testPalette() style.Palette {
	return style.Palette{
		style.Error: testError, style.Warning: testWarning, style.Success: testSuccess, style.Info: testInfo,
		style.Text: testText, style.TextMuted: testMuted, style.TextSubtle: testSubtle,
		style.Surface: testSurface, style.Border: testBorder,
	}
}

func TestExtensionErrorNoticeUsesBlockWithShortPath(t *testing.T) {
	c := Chat{palette: testPalette()}
	lines := []string{
		" Extension \"command:prune\" error:",
		" /tmp/opencode/shots/run-abc/work/.pi/crush-cache-aware-prune.json: enabled must be true or",
		" false",
	}

	got := c.noticeLines(frontend.Lines{Lines: lines}, 80)
	plain := ansi.Strip(strings.Join(got, "\n"))

	if !strings.Contains(plain, "│ Error") {
		t.Fatalf("missing error block: %q", plain)
	}

	if strings.Contains(plain, `Extension "command:prune"`) {
		t.Fatalf("raw extension prefix kept: %q", plain)
	}

	if !strings.Contains(plain, `/tmp/…/crush-cache-aware-prune.json: enabled must be true or false`) {
		t.Fatalf("path was not middle-truncated: %q", plain)
	}

	for _, line := range got {
		if w := ansi.StringWidth(line); w > 80 {
			t.Fatalf("line wider than 80: %d %q", w, ansi.Strip(line))
		}
	}
}

func TestCompressCardUsesStatusIconAndWraps(t *testing.T) {
	c := Chat{palette: testPalette()}
	result := []string{
		"kept the paths and the cache result",
		"\x1b[38;2;126;136;142mCompressed the output of 2 tool call(s). It takes effect from the next request. " +
			"The warm cache will be rebuilt.\x1b[39m",
	}
	card := frontend.ToolCard{
		Name: toolCompress, Status: frontend.ToolDone,
		Arguments: map[string]any{"tool_call_ids": []any{"a", "b"}}, Result: result,
	}
	lines := c.toolLines("compress", card, 80)

	plain := ansi.Strip(strings.Join(lines, "\n"))
	if !strings.Contains(plain, style.Status("done").Glyph+" Compress 2 outputs") {
		t.Fatalf("header = %q", plain)
	}

	if !strings.Contains(plain, "The warm cache will be rebuilt.") {
		t.Fatalf("result was cut instead of wrapped: %q", plain)
	}

	for _, line := range lines {
		if w := ansi.StringWidth(line); w > 80+2 {
			t.Fatalf("line wider than the pane: %d %q", w, ansi.Strip(line))
		}
	}
}

func TestDismissedAskUsesWarningIconAndBar(t *testing.T) {
	c := Chat{palette: testPalette()}
	card := frontend.ToolCard{
		Name: "ask", Status: frontend.ToolDone,
		Output: "The user dismissed the questions without answering. Ask them in chat or continue with what you know.",
	}
	lines := c.toolLines("ask", card, 80)

	plain := ansi.Strip(strings.Join(lines, "\n"))
	if !strings.Contains(plain, style.Status("dismissed").Glyph+" Ask") {
		t.Fatalf("dismissed ask header = %q", plain)
	}

	if strings.Contains(plain, style.Status("done").Glyph+" Ask") {
		t.Fatalf("dismissed ask still shows done: %q", plain)
	}

	if !strings.Contains(lines[0], "38;2;215;166;95m"+style.Status("dismissed").Glyph) {
		t.Fatalf("dismissed ask icon is not Warning: %q", lines[0])
	}

	if !strings.Contains(lines[1], "38;2;215;166;95m"+style.BorderThin) {
		t.Fatalf("dismissed ask bar is not Warning: %q", lines[1])
	}
}

func TestDeniedCardKeepsErrorIconAndBar(t *testing.T) {
	c := Chat{palette: testPalette()}
	card := frontend.ToolCard{
		Name: toolTodo, Status: frontend.ToolError,
		Output: "The user denied this todo call. Ask them how to proceed instead of retrying.",
	}
	lines := c.toolLines("todo", card, 80)

	plain := ansi.Strip(strings.Join(lines, "\n"))
	if !strings.Contains(plain, style.Status("failed").Glyph+" To-Do") {
		t.Fatalf("denied card header = %q", plain)
	}

	if !strings.Contains(lines[0], "38;2;229;115;115m"+style.Status("failed").Glyph) {
		t.Fatalf("denied card icon is not Error: %q", lines[0])
	}

	if !strings.Contains(lines[1], "38;2;229;115;115m"+style.BorderThin) {
		t.Fatalf("denied card bar is not Error: %q", lines[1])
	}
}

func TestGoalStatusNoticeUsesKeyValueBlock(t *testing.T) {
	c := Chat{palette: testPalette()}
	lines := c.draw("goal", frontend.Toast{
		Text: "Goal: Blocked capture\nStatus: paused\nTurns: 0/20\nTokens: 1000/200000\n" +
			"Stop reason: blocked (waiting for review)",
	}, 80)

	plain := ansi.Strip(strings.Join(lines, "\n"))
	for _, want := range []string{
		"  Goal        Blocked capture", "  Status      paused", "  Turns       0/20",
		"  Tokens      1000/200000", "  Stop reason blocked (waiting for review)",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("goal status block missing %q:\n%s", want, plain)
		}
	}

	if !strings.Contains(lines[0], "38;2;185;183;196mGoal") {
		t.Fatalf("goal status key is not muted: %q", lines[0])
	}

	if !strings.Contains(lines[0], "38;2;226;224;232mBlocked capture") {
		t.Fatalf("goal status value is not text: %q", lines[0])
	}
}

func TestBlockedGoalUsesWarningIconAndBar(t *testing.T) {
	c := Chat{palette: testPalette()}
	card := frontend.ToolCard{
		Name: "goal", Status: frontend.ToolDone,
		Arguments: map[string]any{"action": "blocked", "reason": "waiting for review"},
		Output:    "Goal paused as blocked: waiting for review",
	}
	lines := c.toolLines("goal", card, 80)

	plain := ansi.Strip(strings.Join(lines, "\n"))
	if !strings.Contains(plain, style.Status("blocked").Glyph+" Goal") {
		t.Fatalf("blocked goal header = %q", plain)
	}

	if strings.Contains(plain, style.Status("done").Glyph+" Goal") {
		t.Fatalf("blocked goal still shows done: %q", plain)
	}

	if !strings.Contains(lines[0], "38;2;215;166;95m"+style.Status("blocked").Glyph) {
		t.Fatalf("blocked goal icon is not Warning: %q", lines[0])
	}

	if !strings.Contains(lines[1], "38;2;215;166;95m"+style.BorderThin) {
		t.Fatalf("blocked goal bar is not Warning: %q", lines[1])
	}
}

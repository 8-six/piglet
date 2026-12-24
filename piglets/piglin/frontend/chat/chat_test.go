package chat

import (
	"strings"
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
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
		style.Danger: testError, style.Warning: testWarning, style.Success: testSuccess, style.Info: testInfo,
		style.Text: testText, style.TextMuted: testMuted, style.TextSubtle: testSubtle,
		style.Surface: testSurface, style.Border: testBorder,
	}
}

func TestChat_ExtensionErrorNoticeUsesShortPath(t *testing.T) {
	c := Chat{palette: testPalette()}
	lines := []string{
		" Extension \"command:prune\" error:",
		" /tmp/opencode/shots/run-abc/work/.pi/pig-prune.json: enabled must be true or",
		" false",
	}

	got := c.noticeLines(frontend.Lines{Lines: lines}, 80)
	plain := ansi.Strip(strings.Join(got, "\n"))

	if !strings.Contains(plain, "✗ Error") {
		t.Fatalf("missing error block: %q", plain)
	}

	if strings.Contains(plain, `Extension "command:prune"`) {
		t.Fatalf("raw extension prefix kept: %q", plain)
	}

	if !strings.Contains(plain, `/tmp/…/pig-prune.json: enabled must be true or false`) {
		t.Fatalf("path was not middle-truncated: %q", plain)
	}

	for _, line := range got {
		if w := ansi.StringWidth(line); w > 80 {
			t.Fatalf("line wider than 80: %d %q", w, ansi.Strip(line))
		}
	}
}

func TestChat_CompressCardWraps(t *testing.T) {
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
	lines := c.mixTool("compress", card, 80)

	plain := ansi.Strip(strings.Join(lines, "\n"))
	if !strings.Contains(plain, "compress  2 outputs") {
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

// warning and failure are the testPalette's Warning and Error foregrounds.
const (
	warning = "38;2;215;166;95m"
	failure = "38;2;229;115;115m"
)

func TestChat_DismissedAskSaysSoInWarning(t *testing.T) {
	c := Chat{palette: testPalette()}
	card := frontend.ToolCard{
		Name: toolAsk, Status: frontend.ToolDone,
		Output: "The user dismissed the questions without answering. Ask them in chat or continue with what you know.",
	}
	lines := c.mixTool(toolAsk, card, 80)

	plain := ansi.Strip(strings.Join(lines, "\n"))
	if !strings.Contains(plain, "dismissed without an answer") {
		t.Fatalf("dismissed ask body = %q", plain)
	}

	if !strings.Contains(lines[0], warning+"dismissed") {
		t.Fatalf("dismissed ask word is not Warning: %q", lines[0])
	}

	if !strings.Contains(lines[0], warning+icon.Warning.String()) {
		t.Fatalf("dismissed ask mark is not Warning: %q", lines[0])
	}
}

func TestChat_DeniedCardSaysSoInError(t *testing.T) {
	c := Chat{palette: testPalette()}
	card := frontend.ToolCard{
		Name: toolTodo, Status: frontend.ToolError,
		Output: "The user denied this todo call. Ask them how to proceed instead of retrying.",
	}
	lines := c.mixTool("todo", card, 80)

	plain := ansi.Strip(strings.Join(lines, "\n"))
	if !strings.Contains(plain, "Denied by you") {
		t.Fatalf("denied card body = %q", plain)
	}

	if !strings.Contains(lines[0], failure+"denied") {
		t.Fatalf("denied card word is not Error: %q", lines[0])
	}

	if !strings.Contains(lines[0], failure+icon.Failed.String()) {
		t.Fatalf("denied card mark is not Error: %q", lines[0])
	}
}

func TestChat_GoalStatusNoticeUsesKeyValueBlock(t *testing.T) {
	c := Chat{palette: testPalette()}
	lines := c.draw("goal", frontend.Toast{
		Text: "Goal: Blocked capture\nStatus: paused\nTurns: 0/20\nTokens: 1000/200000\n" +
			"Stop reason: blocked (waiting for review)",
	}, 80)

	plain := ansi.Strip(strings.Join(lines, "\n"))
	for _, want := range []string{
		"  Goal        Blocked capture", "  Status      paused", "  Turns       0/20",
		"  Tokens      1k/200k", "  Stop reason blocked (waiting for review)",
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

func TestChat_BlockedGoalSaysSoInWarning(t *testing.T) {
	c := Chat{palette: testPalette()}
	card := frontend.ToolCard{
		Name: "goal", Status: frontend.ToolDone,
		Arguments: map[string]any{"action": "blocked", "reason": "waiting for review"},
		Output:    "Goal paused as blocked: waiting for review",
	}
	lines := c.mixTool("goal", card, 80)

	plain := ansi.Strip(strings.Join(lines, "\n"))
	if !strings.Contains(plain, "Goal paused as blocked: waiting for review") {
		t.Fatalf("blocked goal body = %q", plain)
	}

	if !strings.Contains(lines[0], warning+"blocked") {
		t.Fatalf("blocked goal word is not Warning: %q", lines[0])
	}

	if !strings.Contains(lines[0], warning+icon.Warning.String()) {
		t.Fatalf("blocked goal mark is not Warning: %q", lines[0])
	}
}

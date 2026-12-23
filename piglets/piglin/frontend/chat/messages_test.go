package chat

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

func TestExtensionErrorMessage_JoinsWrappedLines(t *testing.T) {
	got, ok := extensionErrorMessage([]string{` Extension "x" error: a`, "", " b"})
	if !ok || got != "a b" {
		t.Errorf("message = %q, %v", got, ok)
	}

	if _, ok = extensionErrorMessage([]string{"other"}); ok {
		t.Error("another notice is an error")
	}

	if shortenErrorPath("no path: x", 10) != "no path: x" {
		t.Error("text without a path changed")
	}
}

func TestGoalStatusRows_NeedsTheLabelsInOrder(t *testing.T) {
	text := "Goal: ship\nStatus: active\nTurns: 1\nTokens: 2"

	rows, ok := goalStatusRows(style.Palette{}, text, 40)
	if !ok || len(rows) != 4 || !strings.Contains(ansi.Strip(rows[0]), "ship") {
		t.Errorf("rows = %q, %v", rows, ok)
	}

	for _, bad := range []string{"Goal: a", strings.Replace(text, "Status", "State", 1)} {
		if _, ok = goalStatusRows(style.Palette{}, bad, 40); ok {
			t.Errorf("%q parsed", bad)
		}
	}

	if got := prefixed([]string{"a"}, "> "); got[0] != "> a" {
		t.Errorf("prefixed = %q", got)
	}
}

func TestTrimNotice_LeavesTheTextOfANotice(t *testing.T) {
	t.Parallel()

	rule := strings.Repeat(style.SectionSeparator, 9)
	if got := trimNotice([]string{"", rule, "a", "", "b", " ", rule}); strings.Join(got, "|") != "a||b" {
		t.Errorf("notice = %q", got)
	}

	if got := trimNotice([]string{"", rule}); len(got) != 0 {
		t.Errorf("an empty notice = %q", got)
	}
}

func TestOnColumn_MovesOnlyWhatPiGDrewAtTheEdge(t *testing.T) {
	t.Parallel()

	if got := onColumn([]string{" - a ", "", "   b "}); strings.Join(got, "|") != "  - a| |    b" {
		t.Errorf("notice = %q", got)
	}

	if got := onColumn([]string{"a", " b"}); strings.Join(got, "|") != "a| b" {
		t.Errorf("a notice of ours = %q", got)
	}
}

func TestFitParts_DropsWholeParts(t *testing.T) {
	t.Parallel()

	parts := []string{"model", "1s", "5k in", "x"}
	for room, want := range map[int]string{4: "mod…", 9: "model·1s", 14: "model·1s·5k in"} {
		if got := fitParts(parts, "·", room); got != want {
			t.Errorf("room %d = %q, want %q", room, got, want)
		}
	}
}

func TestGoalValue_SaysCancelled(t *testing.T) {
	t.Parallel()

	if got := goalValue("Stop reason", "aborted"); got != wordCancelled {
		t.Errorf("stop reason = %q", got)
	}

	if got := goalValue("Status", "paused"); got != "paused" {
		t.Errorf("status = %q", got)
	}
}

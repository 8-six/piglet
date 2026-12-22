package chat

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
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

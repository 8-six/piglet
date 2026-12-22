package chat

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
)

func plainText(rows []string) string { return ansi.Strip(strings.Join(rows, "\n")) }

func TestMixTodos_MarksEachState(t *testing.T) {
	c := Chat{}
	got := plainText(c.mixTodos("t", fe.ToolCard{Arguments: map[string]any{"todos": []any{
		map[string]any{"content": "a", "status": todoCompleted},
		map[string]any{"content": "b", "status": "in_progress", "activeForm": "doing b"},
		map[string]any{"content": "c"},
	}}}))

	if got != "[x] a\n[~] doing b\n[ ] c" {
		t.Errorf("todos = %q", got)
	}
}

func TestMixTodos_CutsALongListAroundTheItemInProgress(t *testing.T) {
	todos := make([]any, 30)
	for i := range todos {
		todos[i] = map[string]any{"content": "item " + strconv.Itoa(i), "status": "pending"}
	}

	todos[20] = map[string]any{"content": "now", "status": todoInProgress}
	card := fe.ToolCard{Arguments: map[string]any{"todos": todos}}
	c := Chat{toolRows: 6}

	got := c.mixTodos("t", card)

	text := plainText(got)
	if len(got) != 7 || !strings.Contains(text, "[~] now") || !strings.Contains(text, "+24 lines") {
		t.Errorf("cut = %q", got)
	}

	card.Expanded = true
	if got := c.mixTodos("t", card); len(got) != 30 {
		t.Errorf("open = %d rows", len(got))
	}
}

func TestMixAnswers_ShowsQuestionsOnlyWhenSeveral(t *testing.T) {
	c := Chat{}
	card := fe.ToolCard{Output: "The user answered:\n- \"Q?\": yes\nloose line"}

	card.Arguments = map[string]any{"questions": []any{1}}
	if got := plainText(c.mixAnswers(card, 40)); got != "yes\nloose line" {
		t.Errorf("one = %q", got)
	}

	card.Arguments = map[string]any{"questions": []any{1, 2}}
	if got := plainText(c.mixAnswers(card, 40)); got != "Q?\nyes\nloose line" {
		t.Errorf("two = %q", got)
	}

	card.Output = askDismissed
	if got := plainText(c.mixAnswers(card, 40)); !strings.Contains(got, "dismissed") {
		t.Errorf("dismissed = %q", got)
	}
}

func TestDeniedReason_ComesFromTheError(t *testing.T) {
	card := fe.ToolCard{Name: toolBash, Status: fe.ToolError, Output: deniedPrefix + "bash call: use rg"}

	if reason, denied := deniedReason(card); !denied || reason != "use rg" {
		t.Errorf("reason = %q, %v", reason, denied)
	}

	card.Status = fe.ToolDone
	if _, denied := deniedReason(card); denied {
		t.Error("a finished call was denied")
	}
}

func TestShortIDAndExitLine(t *testing.T) {
	for id, want := range map[string]string{
		"explore-abcdefghij-12": "explore-abcd…-12", "0123456789abcdefgh": "01234567", "short": "short",
	} {
		if got := shortID(id); got != want {
			t.Errorf("shortID(%q) = %q", id, got)
		}
	}

	body := []string{"out", "", "Command exited with code 2", ""}
	if got := trimExitLine(body); !slices.Equal(got, []string{"out"}) {
		t.Errorf("trimmed = %q", got)
	}

	if got := trimExitLine([]string{"out"}); len(got) != 1 {
		t.Errorf("kept = %q", got)
	}
}

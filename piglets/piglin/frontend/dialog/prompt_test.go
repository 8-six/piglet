package dialog

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

const allowSession = "Allow for this session"

func TestPermission_ParsesAsk(t *testing.T) {
	t.Parallel()

	got, ok := ParseAsk("Allow bash? git push origin main (rule bash git push *)")
	if !ok || got != (Ask{Tool: toolBash, Subject: "git push origin main"}) {
		t.Errorf("ParseAsk = %+v, %v, want bash and the command", got, ok)
	}

	if _, ok := ParseAsk("Pick a model"); ok {
		t.Error("ParseAsk read a call from a title that names none")
	}
}

func TestPermission_ReasonField(t *testing.T) {
	t.Parallel()

	lines := []string{"", "─────", "", " Why deny this bash call?", "", "> open a pull request   ", "", " enter submit"}

	tool, text, ok := ReasonField(lines)
	if !ok || tool != toolBash || text != "open a pull request" {
		t.Errorf("ReasonField = %q, %q, %v, want bash and the typed text", tool, text, ok)
	}

	if _, _, ok := ReasonField([]string{"> hello"}); ok {
		t.Error("ReasonField read a reason from lines that ask for none")
	}
}

func TestPermission_Choices(t *testing.T) {
	t.Parallel()

	ask := Ask{Tool: toolBash, Subject: "git push origin main"}
	tests := []struct {
		name  string
		width int
		want  string
	}{
		{name: "room for the command", width: 80, want: "Yes, and don't ask again for git push origin main this session"},
		{name: "narrow", width: 60, want: "Yes, and don't ask again for this command this session"},
		{name: "narrowest", width: 40, want: "Yes, and don't ask again this session"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := permissionChoices(ask, allowSession, tt.width); got != tt.want {
				t.Errorf("permissionChoices(%d) = %q, want %q", tt.width, got, tt.want)
			}
		})
	}
}

func TestPermission_PromptRows(t *testing.T) {
	sel := fe.Selector{
		Title: "Allow bash? git push origin main (rule bash git push *)", Selected: "0",
		Items: []fe.SelectorItem{
			{ID: "0", Label: "Allow"},
			{ID: "1", Label: allowSession},
			{ID: "2", Label: "Deny"},
			{ID: "3", Label: "Deny with a reason"},
		},
	}

	w := PermissionPrompt(style.Resolve(nil), "selector.1", sel, 80, "")
	plain := ansi.Strip(strings.Join(w.Rows, "\n"))

	for _, want := range []string{"$ git push origin main", "Do you want to proceed?", "1. Yes", "4. No, and tell"} {
		if !strings.Contains(plain, want) {
			t.Errorf("prompt rows lack %q:\n%s", want, plain)
		}
	}

	if strings.Contains(plain, "rule") {
		t.Errorf("prompt rows show the rule:\n%s", plain)
	}

	if w.Title != "Bash command" || w.List == nil || w.List.Top != 3 || len(w.List.Rows) != 4 {
		t.Errorf("prompt = %q with list %+v, want Bash command and 4 rows from row 3", w.Title, w.List)
	}
}

func TestPermissionPrompt_WrapsALongCommandInsteadOfCuttingIt(t *testing.T) {
	ask := Ask{Tool: toolBash, Subject: "echo " + strings.Repeat("a", 90) + " && rm -rf /tmp/x"}

	rows := subjectRows(style.Palette{}, ask, 40)

	var text strings.Builder

	for _, row := range rows {
		_, _ = text.WriteString(strings.TrimSpace(ansi.Strip(row)))
	}

	if !strings.Contains(text.String(), "rm -rf /tmp/x") || len(rows) < 3 {
		t.Fatalf("rows = %q", rows)
	}

	ask.Subject = strings.Repeat("x ", 600) + "END"

	rows = subjectRows(style.Palette{}, ask, 40)
	if len(rows) != maxSubjectRows || !strings.Contains(ansi.Strip(rows[subjectHead]), "rows hidden") ||
		!strings.Contains(ansi.Strip(rows[len(rows)-1]), "END") {
		t.Fatalf("rows = %q", rows)
	}
}

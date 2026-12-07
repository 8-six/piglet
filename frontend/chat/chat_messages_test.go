package chat

import (
	"strings"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

func TestTextWidth(t *testing.T) {
	tests := []struct{ width, want int }{{1, 1}, {2, 1}, {40, 38}, {500, 120}}

	for _, tt := range tests {
		if got := textWidth(tt.width); got != tt.want {
			t.Errorf("textWidth(%d) = %d, want %d", tt.width, got, tt.want)
		}
	}
}

func TestBlankMessagesDrawNothing(t *testing.T) {
	var c Chat

	for _, role := range []fe.Role{fe.RoleUser, fe.RoleAssistant} {
		if got := c.drawText(fe.MarkdownText{Role: role, Text: " \n "}, 40); len(got) != 0 {
			t.Errorf("blank text of role %v drew %q", role, got)
		}
	}
}

func TestAssistantBlockHasItsLabelAndIndentedText(t *testing.T) {
	var c Chat

	rows := c.drawText(fe.MarkdownText{Role: fe.RoleAssistant, Text: "answer"}, 40)
	if len(rows) < 2 {
		t.Fatalf("rows = %q, want a header and a body", rows)
	}

	if !strings.Contains(plain(rows[:1]), "Assistant") || !strings.HasPrefix(plain(rows[1:2]), "    answer") {
		t.Errorf("rows = %q", rows)
	}
}

func TestErrorLinesWrapAndIndent(t *testing.T) {
	var c Chat

	rows := c.errorLines([]string{strings.Repeat("word ", 30)}, 40)
	if len(rows) < 2 {
		t.Fatalf("a long error stayed on %d row", len(rows))
	}

	for _, row := range rows {
		if !strings.HasPrefix(row, "  ") {
			t.Errorf("row %q is not indented", row)
		}
	}
}

func TestNoticeWithoutASkillKeepsItsLines(t *testing.T) {
	var c Chat

	got := c.noticeLines(fe.Lines{Lines: []string{"one", "two"}}, 40)
	if strings.Join(got, "|") != "one|two" {
		t.Errorf("lines = %q", got)
	}
}

func TestPrefixedPrefixesEveryRow(t *testing.T) {
	got := prefixed([]string{"a", "", "b"}, "> ")
	if strings.Join(got, "|") != "> a|> |> b" {
		t.Errorf("prefixed = %q", got)
	}
}

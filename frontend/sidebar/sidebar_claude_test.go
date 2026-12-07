package sidebar

import (
	"strings"
	"testing"
)

func TestClaudeRowsNameTheLoginAndFastMode(t *testing.T) {
	tests := []struct {
		name  string
		state Claude
		want  []string
	}{
		{name: "unknown default", state: Claude{}, want: []string{"default login", "plan unknown", "fast mode", "off"}},
		{
			name: "profile on max", state: Claude{Plan: "max", Fast: true, Account: "work"},
			want: []string{"work", "Max", "fast mode", "on"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := strings.Join(plain(claudeRows(palette(), &tt.state, 40)), "\n")
			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("rows %q lack %q", got, want)
				}
			}
		})
	}
}

func TestClaudeSectionShowsOnlyOncePublished(t *testing.T) {
	without := strings.Join(plain(content(palette(), Input{}, 40)), "\n")
	if strings.Contains(without, titleClaude) {
		t.Error("the Claude Code section shows before crush-claude-agent published")
	}

	with := strings.Join(plain(content(palette(), Input{Live: Live{Claude: &Claude{Plan: "pro"}}}, 40)), "\n")
	if !strings.Contains(with, titleClaude) || !strings.Contains(with, "Pro") {
		t.Errorf("sidebar lacks the Claude Code section:\n%s", with)
	}
}

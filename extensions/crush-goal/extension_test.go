package crushgoal

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/cards"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestMarkerShape(t *testing.T) {
	m := &marker{}

	lines := m.Render(80)
	if len(lines) != 3 || lines[0] != ReportTitle || !strings.Contains(lines[len(lines)-1], "esc close") {
		t.Fatalf("marker lines = %#v", lines)
	}

	res, err := m.HandleInput("\x1b")
	if err != nil || !res.Done {
		t.Fatalf("HandleInput(esc) = %+v, %v", res, err)
	}

	res, err = m.HandleMouse(sdk.MouseEvent{Type: sdk.MouseClick, Button: sdk.MouseButtonLeft})
	if err != nil || !res.Done {
		t.Fatalf("HandleMouse(click) = %+v, %v", res, err)
	}
}

func TestGoalPromptAndSummary(t *testing.T) {
	state := State{
		Text: "Ship the feature", Status: statusActive, Turns: 2, MaxTurns: MaxTurns, Tokens: 1500, MaxTokens: MaxTokens,
	}

	prompt := goalPrompt(state)
	for _, want := range []string{
		"Goal: Ship the feature", "Status: active", "Turns: 2/20", "Tokens: 1500/200000",
		ToolName, `action "complete"`, `action "blocked"`, "Never change or request new permissions",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt missing %q\n%s", want, prompt)
		}
	}

	summary := summary(State{
		Text: "Ship the feature", Status: statusPaused, Turns: 1, MaxTurns: MaxTurns, Tokens: 10, MaxTokens: MaxTokens,
		StopReason: stopBlocked, Reason: testCredentials,
	})
	for _, want := range []string{"Goal: Ship the feature", "Status: paused", "Stop reason: blocked (need credentials)"} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary missing %q\n%s", want, summary)
		}
	}
}

func TestGoalToolMetadataAndBodyRows(t *testing.T) {
	def := goalTool(&app{})
	if def.Name != ToolName || def.Label != "Goal" || def.Description == "" || def.PromptSnippet == "" {
		t.Fatalf("tool definition = %+v", def)
	}

	guidelines := strings.Join(def.PromptGuidelines, "\n")
	for _, want := range []string{actionComplete, actionBlocked, actionStatus, "never change permissions"} {
		if !strings.Contains(guidelines, want) {
			t.Errorf("guidelines missing %q: %s", want, guidelines)
		}
	}

	rows := goalBody(nil, map[string]any{"action": "blocked", "reason": testCredentials},
		cards.Result{Text: "Goal paused as blocked: need credentials"})

	joined := strings.Join(rows, "\n")
	for _, want := range []string{"goal blocked", testCredentials, "Goal paused as blocked"} {
		if !strings.Contains(joined, want) {
			t.Errorf("goal body missing %q\n%s", want, joined)
		}
	}
}

func TestPillShape(t *testing.T) {
	got := pill(nil, State{Turns: 1, MaxTurns: MaxTurns, Tokens: 1500, MaxTokens: MaxTokens})
	if got != "Goal 1/20 · 1.5K/200.0K" {
		t.Fatalf("pill = %q", got)
	}
}

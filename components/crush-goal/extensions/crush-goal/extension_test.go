package crushgoal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/cards"
)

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
	if got != "Goal 1/20 turns · 1.5k/200k tokens" {
		t.Fatalf("pill = %q", got)
	}
}

func TestGoalSettingsLoader(t *testing.T) {
	agent := t.TempDir()
	path := goalPath(agent)

	cfg, err := loadSettings(agent)
	if err != nil || cfg != defaultSettings() {
		t.Fatalf("defaults = %+v, %v", cfg, err)
	}

	err = os.MkdirAll(filepath.Dir(path), 0o750)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name    string
		body    string
		want    settings
		wantErr bool
	}{
		{"configured", `{"maxText":500,"maxTurns":5,"maxTokens":5000}`, settings{500, 5, 5000}, false},
		{"clamped low", `{"maxText":1,"maxTurns":0,"maxTokens":10}`, settings{100, 1, 1000}, false},
		{"clamped high", `{"maxText":99999,"maxTurns":9999,"maxTokens":999999999}`, settings{20000, 500, 10000000}, false},
		{"broken", `{broken`, defaultSettings(), true},
	}

	for _, tc := range cases {
		err = os.WriteFile(path, []byte(tc.body), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		got, loadErr := loadSettings(agent)
		if (loadErr != nil) != tc.wantErr || got != tc.want {
			t.Fatalf("%s = %+v, %v; want %+v error=%v", tc.name, got, loadErr, tc.want, tc.wantErr)
		}
	}
}

//nolint:cyclop // checks every field of the page
func TestGoalSettingsPage(t *testing.T) {
	path := goalPath(t.TempDir())
	page := settingsPage(path)

	if page.ID != "crush-goal" || page.Title != "Goal" || page.Order != 65 || page.File != path {
		t.Fatalf("page = %+v", page)
	}

	fields := map[string]TabField{}

	for _, group := range page.Groups {
		for _, field := range group.Fields {
			fields[field.Key] = field
		}
	}

	want := map[string]TabField{
		"maxText": {
			Key: "maxText", Type: typeInt, Min: 100, Max: 20000, Default: MaxText, Label: "Objective length",
		},
		"maxTurns": {
			Key: "maxTurns", Type: typeInt, Min: 1, Max: 500, Default: MaxTurns, Label: "Turn budget",
		},
		"maxTokens": {
			Key: "maxTokens", Type: typeInt, Min: 1000, Max: 10000000, Default: MaxTokens, Label: "Token budget",
		},
	}

	if len(fields) != len(want) {
		t.Fatalf("fields = %+v; want %d", fields, len(want))
	}

	for key, expected := range want {
		got, ok := fields[key]
		if !ok || got.Key != expected.Key || got.Type != expected.Type || got.Min != expected.Min ||
			got.Max != expected.Max || got.Default != expected.Default || got.Label != expected.Label || got.Help == "" {
			t.Fatalf("%s = %+v; want %+v", key, got, expected)
		}
	}
}

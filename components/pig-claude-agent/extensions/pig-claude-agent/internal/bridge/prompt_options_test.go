package bridge

import "testing"

func TestParsePromptOptions_ReadsDecodedJSON(t *testing.T) {
	if parsePromptOptions(nil) != nil {
		t.Error("no options parsed to something")
	}

	got := parsePromptOptions(map[string]any{
		"customPrompt": "c", "appendSystemPrompt": "a", "selectedTools": []any{"bash"},
		"contextFiles": []any{map[string]any{"path": "p", "content": "x"}},
		"skills":       []any{map[string]any{"name": "s"}, 1},
		"sections":     map[string]any{"b": "2", "a": "1"},
	})
	in := got.input

	if in.Custom != "c" || in.Append != "a" || in.ContextFiles[0].Path != "p" || len(in.Skills) != 1 ||
		len(in.Sections) != 2 || in.Sections[0].Name != "a" || !got.hasSelected {
		t.Errorf("options = %+v", got)
	}
}

func TestBridge_RecordSystemPromptHidesSkillsWithoutRead(t *testing.T) {
	b := New(Deps{AgentDir: t.TempDir()})
	b.OnBeforeAgentStart(nil, "p", map[string]any{
		"skills": []any{map[string]any{"name": "s"}}, "selectedTools": []any{"bash"},
	})

	got, ok := b.captures.Resolve("p")
	if !ok || got.Skills != nil || got.Source != "before_agent_start" {
		t.Errorf("capture = %+v, %v", got, ok)
	}
}

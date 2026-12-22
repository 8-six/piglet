package pigclaudeagent

import (
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestBeforeAgentStartInput_ReadsPromptAndSections(t *testing.T) {
	sections := sdk.SystemPromptSections{{Name: "b", Value: "2"}, {Name: "a", Value: "1"}}

	for _, raw := range []any{sections, &sections} {
		prompt, options := beforeAgentStartInput(map[string]any{
			"systemPrompt": "p", "systemPromptOptions": map[string]any{"sections": raw},
		})
		got := orderedSections(sections)

		if prompt != "p" || options["sections"] == nil || got[0].Name != "b" {
			t.Errorf("input = %q, %v", prompt, options)
		}
	}

	prompt, options := beforeAgentStartInput(map[string]any{"systemPrompt": (*sdk.SystemPrompt)(nil)})
	if prompt != "" || options != nil {
		t.Errorf("nil prompt = %q, %v", prompt, options)
	}
}

func TestCompactTag_NamesMissingValues(t *testing.T) {
	got := compactTag(map[string]any{"reason": nil})
	if got != "session_compact:null:willRetry=undefined" {
		t.Errorf("tag = %q", got)
	}
}

func TestDefaultBashTimeout_OnlyForClaudeForegroundBash(t *testing.T) {
	event := func(tool string, input map[string]any) map[string]any {
		return map[string]any{"toolName": tool, "input": input}
	}

	in := map[string]any{}
	if !defaultBashTimeout(event("bash", in), ProviderID) || in["timeout"] != bashTimeout {
		t.Errorf("input = %v", in)
	}

	for _, data := range []map[string]any{
		event("read", map[string]any{}),
		event("bash", map[string]any{"timeout": 1}),
		event("bash", map[string]any{"run_in_background": true}),
		event("bash", nil),
	} {
		if defaultBashTimeout(data, ProviderID) {
			t.Errorf("%v got a timeout", data)
		}
	}

	if defaultBashTimeout(event("bash", map[string]any{}), "other") {
		t.Error("another provider got a timeout")
	}
}

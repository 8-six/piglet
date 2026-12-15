package crushproviderclaude

import (
	"fmt"
	"maps"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/promptcapture"
)

// beforeAgentStartInput extracts the prompt text and options from the event payload. Under SDK v0.5.3
// data["systemPrompt"] is a *sdk.SystemPrompt, not a string; a plain string is accepted too.
func beforeAgentStartInput(data map[string]any) (string, map[string]any) {
	prompt := ""

	switch sp := data["systemPrompt"].(type) {
	case interface{ Get() (string, error) }: // *sdk.SystemPrompt, which tests cannot construct
		if p, typed := sp.(*sdk.SystemPrompt); !typed || p != nil {
			prompt, _ = sp.Get()
		}
	case string:
		prompt = sp
	default:
	}

	return prompt, promptOptions(data["systemPromptOptions"])
}

// promptOptions copies systemPromptOptions with the SDK's ordered sections turned into the ordered slice the bridge
// takes.
func promptOptions(raw any) map[string]any {
	src, _ := raw.(map[string]any)
	if src == nil {
		return nil
	}

	out := maps.Clone(src)

	switch s := src["sections"].(type) {
	case *sdk.SystemPromptSections:
		if s != nil {
			out["sections"] = orderedSections(*s)
		}
	case sdk.SystemPromptSections:
		out["sections"] = orderedSections(s)
	default:
	}

	return out
}

func orderedSections(s sdk.SystemPromptSections) []promptcapture.Section {
	out := make([]promptcapture.Section, len(s))
	for i, sec := range s {
		out[i] = promptcapture.Section{Name: sec.Name, Text: sec.Value}
	}

	return out
}

// compactTag is the TypeScript's session_compact:${reason}:willRetry=${willRetry}: an absent value renders as undefined
// and a null one as null, as a template string renders them.
func compactTag(data map[string]any) string {
	show := func(key string) any {
		v, present := data[key]

		switch {
		case !present:
			return "undefined"
		case v == nil:
			return "null"
		}

		return v
	}

	return fmt.Sprintf("session_compact:%v:willRetry=%v", show("reason"), show("willRetry"))
}

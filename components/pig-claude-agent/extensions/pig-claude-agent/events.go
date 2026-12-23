package pigclaudeagent

import (
	"fmt"
	"maps"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/bridge"
	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/ccproto"
	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/promptcapture"
)

// beforeAgentStartInput extracts the prompt text and options from the event payload.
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

// compactTag is session_compact:<reason>:willRetry=<bool>. Absent values print as undefined, null as null.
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

// forward hands an event to the bridge. A panic is swallowed: an event handler must never fail the session.
func forward(fn func(h bridge.Host, data map[string]any)) sdk.EventFunc {
	return func(ctx sdk.Context, data map[string]any) (any, error) {
		defer func() { _ = recover() }()

		fn(host{ctx}, data)

		return nil, nil
	}
}

// sessionStart tells the bridge why the session started and which session file it continues.
func sessionStart(a *app) sdk.EventFunc {
	return forward(func(h bridge.Host, data map[string]any) {
		reason, _ := data["reason"].(string)
		previous, _ := data["previousSessionFile"].(string)
		a.bridge.OnSessionStart(h, reason, previous)
	})
}

// beforeAgentStart hands the bridge the run's system prompt and its options.
func beforeAgentStart(a *app) sdk.EventFunc {
	return forward(func(h bridge.Host, data map[string]any) {
		prompt, options := beforeAgentStartInput(data)
		a.bridge.OnBeforeAgentStart(h, prompt, options)
	})
}

// sessionCompact tells the bridge a compaction finished, tagged as the TypeScript tags it.
func sessionCompact(a *app) sdk.EventFunc {
	return forward(func(h bridge.Host, data map[string]any) { a.bridge.OnSessionCompact(h, compactTag(data)) })
}

// call forwards an event that carries nothing the bridge reads.
func call(fn func(bridge.Host)) sdk.EventFunc {
	return forward(func(h bridge.Host, _ map[string]any) { fn(h) })
}

// endProbes ends the checks of Claude Code's login and version when PiG quits. A switch of session leaves them running.
func endProbes() sdk.EventFunc {
	return forward(func(_ bridge.Host, data map[string]any) {
		if data["reason"] == "quit" {
			ccproto.EndProbes()
		}
	})
}

// bashTimeout is Claude Code's default bash timeout, in seconds.
const bashTimeout = 120

// toolCall gives bash calls of Claude models a 120 s timeout, which Claude Code expects and PiG's bash lacks.
func toolCall() sdk.EventFunc {
	return func(ctx sdk.Context, data map[string]any) (any, error) {
		defer func() { _ = recover() }()

		defaultBashTimeout(data, ctx.ModelProvider())

		return nil, nil
	}
}

// defaultBashTimeout sets the timeout of a foreground bash call that names none, and reports whether it did.
func defaultBashTimeout(data map[string]any, provider string) bool {
	input, _ := data["input"].(map[string]any)
	background, _ := input["background"].(bool)
	runInBackground, _ := input["run_in_background"].(bool)

	if !sdk.IsToolCallEventType("bash", data) || input == nil || input["timeout"] != nil ||
		background || runInBackground || provider != ProviderID {
		return false
	}

	input["timeout"] = bashTimeout

	return true
}

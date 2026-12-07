package crushproviderclaude

import (
	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/bridge"
)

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

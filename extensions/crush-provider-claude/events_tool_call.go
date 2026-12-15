package crushproviderclaude

import "github.com/Pi-in-Go/PiG/extensions/sdk"

// bashTimeout is the timeout in seconds a bash call on a Claude model gets when it names none, which is Claude
// Code's default.
const bashTimeout = 120

// toolCall gives bash calls on Claude model a 120 s timeout: Claude Code models expect one (CC's default);
// PiG's bash has none. It is set on the execution copy PiG hands tool_call handlers, not in the stored call, so PiG's
// history keeps the arguments CC sent and a rebuild matches CC's records (pi-claude-bridge #203). A `background: true`
// or `run_in_background: true` call (crush-bash) does not block the turn, so it gets no default.
func toolCall() sdk.EventFunc {
	return func(ctx sdk.Context, data map[string]any) (any, error) {
		defer func() { _ = recover() }()

		defaultBashTimeout(data, ctx.ModelProvider())

		return nil, nil
	}
}

// defaultBashTimeout sets the timeout of the bash call in data and reports whether it did: only for a bash call on
// provider that names no timeout and is not a background call.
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

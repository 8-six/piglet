package goal

import (
	"encoding/json"
	"slices"
)

// stateFromEntries is the latest pig-goal custom entry on a branch; malformed entries are skipped.
func stateFromEntries(entries []map[string]any) (State, bool) {
	for _, entry := range slices.Backward(entries) {
		if entry["type"] != "custom" || entry["customType"] != EntryType {
			continue
		}

		raw, err := json.Marshal(entry["data"])
		if err != nil {
			continue
		}

		var state State
		if json.Unmarshal(raw, &state) != nil {
			continue
		}

		return state, true
	}

	return State{}, false
}

// lastStopReason is the stop reason of the last assistant message in an agent_end payload when it failed or aborted.
func lastStopReason(data map[string]any) string {
	messages, _ := data["messages"].([]any)

	for _, raw := range slices.Backward(messages) {
		msg, ok := raw.(map[string]any)
		if !ok || msg["role"] != "assistant" {
			continue
		}

		reason, _ := msg["stopReason"].(string)
		if reason == stopError || reason == stopAborted {
			return reason
		}

		return ""
	}

	return ""
}

// usageTokens is the assistant message usage of a message_end payload: totalTokens when present, else input + output.
func usageTokens(data map[string]any) int {
	msg, _ := data["message"].(map[string]any)
	if msg["role"] != "assistant" {
		return 0
	}

	usage, _ := msg["usage"].(map[string]any)
	if usage == nil {
		return 0
	}

	if total := intValue(usage["totalTokens"]); total > 0 {
		return total
	}

	return intValue(usage["input"]) + intValue(usage["output"])
}

// intValue reads a JSON number as an int.
func intValue(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case json.Number:
		i, _ := n.Int64()

		return int(i)
	default:
		return 0
	}
}

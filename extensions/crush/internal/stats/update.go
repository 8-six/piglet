package stats

// Update reads a message_update event: the characters its delta carries, and what the provider has counted in the
// partial message. ok is false for any role but the assistant's. It reads the map directly, since an update comes for
// every token and the message can be long.
func Update(data map[string]any) (chars int, counted DeltaUsage, ok bool) {
	message, isMap := data["message"].(map[string]any)
	if !isMap {
		return 0, DeltaUsage{}, false
	}

	if role, isString := message["role"].(string); !isString || role != RoleAssistant {
		return 0, DeltaUsage{}, false
	}

	if event, isMap := data["assistantMessageEvent"].(map[string]any); isMap {
		if delta, isString := event["delta"].(string); isString {
			chars = len([]rune(delta))
		}
	}

	if usage, isMap := message["usage"].(map[string]any); isMap {
		v, present := usage["output"]
		counted.Output, counted.HasOutput = number(v), present && v != nil
		v, present = usage["input"]
		counted.Input, counted.HasInput = number(v), present && v != nil
		v, present = usage["cacheRead"]
		counted.CacheRead, counted.HasCacheRead = number(v), present && v != nil
	}

	return chars, counted, true
}

// number reads a JSON number of any Go numeric type, 0 for anything else.
func number(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	default:
		return 0
	}
}

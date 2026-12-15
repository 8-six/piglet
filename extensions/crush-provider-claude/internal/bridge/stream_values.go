package bridge

import (
	"encoding/json"
)

// Every function here that takes a *QueryContext locks q.mu itself, once, and calls only *Locked helpers underneath.
// Pushing to a ModelEventStream never blocks, so events are pushed under the lock.

func mapStopReason(s string) string {
	switch s {
	case kindToolUse:
		return kindToolUseCamel
	case "max_tokens":
		return stopLength
	}

	return stopStop
}

// parsePartialJSON returns the decoded object, or nil when s is empty or not a JSON object.
func parsePartialJSON(s string) map[string]any {
	if s == "" {
		return nil
	}

	var m map[string]any

	err := json.Unmarshal([]byte(s), &m)
	if err != nil {
		return nil
	}

	return m
}

// deepCopy copies the JSON-shaped values assistant messages are made of. Events carry copies because the SDK marshals
// them asynchronously while the message keeps mutating. Strings are shared, so a copy costs the turn's blocks and keys,
// not its text. shortcut: every event copies the whole turn so far, O(events x blocks); share immutable blocks if long
// turns show up in profiles.
func deepCopy(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, e := range t {
			out[k] = deepCopy(e)
		}

		return out
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = deepCopy(e)
		}

		return out
	}

	return v
}

// typed returns v as a T, or T's zero value when v holds something else.
func typed[T any](v any) T {
	t, ok := v.(T)
	if !ok {
		var zero T

		return zero
	}

	return t
}

func obj(v any) map[string]any { return typed[map[string]any](v) }

func str(v any) string { return typed[string](v) }

func list(v any) []any { return typed[[]any](v) }

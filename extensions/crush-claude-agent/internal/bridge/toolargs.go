package bridge

import (
	"slices"
	"strings"
)

// piToolNameFor maps a Claude Code tool name to pi's, trying the lower-cased name second. ok is false for a tool the
// bridge does not serve.
func piToolNameFor(name string, customToolNameToPi map[string]string) (string, bool) {
	if pi, ok := customToolNameToPi[name]; ok {
		return pi, true
	}

	pi, ok := customToolNameToPi[strings.ToLower(name)]

	return pi, ok
}

// sdkKeyRenames returns the Claude Code parameter names that differ from pi's native ones, by lower-case tool name.
// Keys not listed pass through unchanged, so new pi params work automatically.
func sdkKeyRenames(toolName string) map[string]string {
	switch toolName {
	case "read", "write":
		return map[string]string{keyFilePath: keyPath}
	case "edit":
		return map[string]string{
			keyFilePath:  keyPath,
			"old_string": "oldText", "new_string": "newText",
			"old_text": "oldText", "new_text": "newText",
		}
	default:
		return nil
	}
}

// mapToolArgs renames SDK tool args to pi's. Pi's own prepareArguments hooks handle structural transforms. When two
// keys rename to the same name the first one wins, in the order of the sorted keys (Go maps carry no insertion order).
func mapToolArgs(toolName string, args map[string]any) map[string]any {
	renames := sdkKeyRenames(strings.ToLower(toolName))
	result := make(map[string]any, len(args))
	// Originals first, so a native key beats an alias that renames onto it.
	for key, value := range args {
		if _, aliased := renames[key]; !aliased {
			result[key] = value
		}
	}

	for _, key := range sortedKeys(args) {
		if piKey, aliased := renames[key]; aliased {
			if _, taken := result[piKey]; !taken {
				result[piKey] = args[key]
			}
		}
	}
	// Pi bash has no default timeout; add a safety default.
	if strings.ToLower(toolName) == "bash" && result["timeout"] == nil {
		result["timeout"] = 120
	}

	return result
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	return keys
}

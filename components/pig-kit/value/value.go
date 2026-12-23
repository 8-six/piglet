// Package value reads the loosely typed values of PiG's JSON payloads: tool arguments, event data and session entries.
package value

// As returns v as T, or the zero value, so a bad field reads as empty.
//
//nolint:ireturn // a generic cast returns its type parameter
func As[T any](v any) T {
	t, ok := v.(T)
	if !ok {
		var zero T

		return zero
	}

	return t
}

// Clone copies the maps and slices of a decoded JSON value; the rest is shared.
func Clone(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, e := range t {
			out[k] = Clone(e)
		}

		return out
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = Clone(e)
		}

		return out
	}

	return v
}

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
